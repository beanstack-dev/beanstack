package images

import (
	"beanstack/internal/shared/logging"
	"beanstack/oci/archive"
	"beanstack/oci/download"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"beanstack/internal/utils/files"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"golang.org/x/sys/unix"
)

type ImageDownloader interface {
	// EnsureImageIsDownloaded starts goroutines to download the image, or wait for an in-progress download of the same image.
	// The first returned channel reports download progress, downloading blocks if the progress is not read.
	// The second returned channel only reports a single result, either an error value or nil.
	// after the second channel reports the result, both channels are closed and the goroutines exit.
	EnsureImageIsDownloaded(imageUrl string, imageHash string) (<-chan DownloadProgress, <-chan error)

	EnsureOciImageIsDownloaded(ociImageUrl string) (<-chan DownloadProgress, <-chan error)

	EnsureKernelIsDownloaded(kernelUrl string) (<-chan DownloadProgress, <-chan error)
	ConvertOciToMicroVmImage(url string) (<-chan DownloadProgress, <-chan error)

	// CleanupTempDirectory empties the temporary storage directory without deleting the directory itself
	CleanupTempDirectory() error
}

type DownloadProgress struct {
	Current int64
	Total   int64
}

type imageDownloader struct {
	storageDirectory           string
	kernelStorageDirectory     string
	convertedOciImageDirectory string
	tempStorageDirectory       string
	ociStorageDirectory        string

	currentDownloads map[string]*ongoingDownload
	mu               sync.Mutex
}

type downloadListener struct {
	progress chan DownloadProgress
	result   chan error
}

type downloadType string

const (
	OciDownload    downloadType = "oci"
	ImageDownload  downloadType = "image"
	KernelDownload downloadType = "kernel"
	OciConvert     downloadType = "oci-convert"
)

type ongoingDownload struct {
	type_ downloadType

	url  string
	hash string

	addListenerChannel chan downloadListener
	progressChannel    chan DownloadProgress
	resultChannel      chan error
}

func newOciDownload(url string) *ongoingDownload {
	return newOngoingDownload(OciDownload, url, "")
}

func newImageDownload(url string, hash string) *ongoingDownload {
	return newOngoingDownload(ImageDownload, url, hash)
}

func newKernelDownload(url string, hash string) *ongoingDownload {
	return newOngoingDownload(KernelDownload, url, hash)
}

func newOciConvertDownload(url string) *ongoingDownload {
	return newOngoingDownload(OciConvert, url, "")
}

func newOngoingDownload(type_ downloadType, url string, hash string) *ongoingDownload {
	return &ongoingDownload{
		type_:              type_,
		url:                url,
		hash:               hash,
		addListenerChannel: make(chan downloadListener),
		progressChannel:    make(chan DownloadProgress, 1),
		resultChannel:      make(chan error, 1),
	}
}

func NewDownloader(
	storageDirectory string,
	kernelStorageDirectory string,
	convertedOciImageDirectory string,
	tempDirectory string,
	ociStorageDirectory string,
) ImageDownloader {
	return &imageDownloader{
		storageDirectory:           storageDirectory,
		kernelStorageDirectory:     kernelStorageDirectory,
		convertedOciImageDirectory: convertedOciImageDirectory,
		tempStorageDirectory:       tempDirectory,
		ociStorageDirectory:        ociStorageDirectory,
		currentDownloads:           make(map[string]*ongoingDownload),
	}
}

func (d *imageDownloader) CleanupTempDirectory() error {
	dir, err := os.ReadDir(d.tempStorageDirectory)
	if err != nil {
		return err
	}

	var errs []error

	for _, entry := range dir {
		name := entry.Name()

		// I think this might not be necessary; ReadDir doesn't seem to return '.' and '..'.
		// But I don't know if that behaviour is guaranteed.
		// Readdir in C does return them.
		if name == "." || name == ".." {
			continue
		}

		err := os.RemoveAll(path.Join(d.tempStorageDirectory, name))
		if err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("deleting contents of temp dir: %w", errors.Join(errs...))
	}

	return nil
}

func (d *imageDownloader) ConvertOciToMicroVmImage(url string) (<-chan DownloadProgress, <-chan error) {
	return d.ensureResourceIsDownloaded(fmt.Sprintf("%s:%s", OciConvert, url), func() *ongoingDownload {
		return newOciConvertDownload(url)
	})
}

func (d *imageDownloader) EnsureKernelIsDownloaded(kernelUrl string) (<-chan DownloadProgress, <-chan error) {
	return d.ensureResourceIsDownloaded(fmt.Sprintf("%s:%s", KernelDownload, kernelUrl), func() *ongoingDownload {
		return newKernelDownload(kernelUrl, "")
	})
}

func (d *imageDownloader) EnsureOciImageIsDownloaded(ociImageUrl string) (<-chan DownloadProgress, <-chan error) {
	return d.ensureResourceIsDownloaded(fmt.Sprintf("%s:%s", OciDownload, ociImageUrl), func() *ongoingDownload {
		return newOciDownload(ociImageUrl)
	})
}

func (d *imageDownloader) EnsureImageIsDownloaded(imageUrl string, imageHash string) (<-chan DownloadProgress, <-chan error) {
	return d.ensureResourceIsDownloaded(fmt.Sprintf("%s:%s:%s", ImageDownload, imageUrl, imageHash), func() *ongoingDownload {
		return newImageDownload(imageUrl, imageHash)
	})
}

func (d *imageDownloader) ensureResourceIsDownloaded(key string, downloadFactory func() *ongoingDownload) (<-chan DownloadProgress, <-chan error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	progressChannel := make(chan DownloadProgress, 1)
	resultChannel := make(chan error, 1)

	dl, ok := d.currentDownloads[key]

	if !ok {
		dl = downloadFactory()
		d.currentDownloads[key] = dl
		go d.fanout(dl.addListenerChannel, dl.progressChannel, dl.resultChannel)
		go d.execute(dl)
	}

	dl.addListenerChannel <- downloadListener{
		progress: progressChannel,
		result:   resultChannel,
	}

	return progressChannel, resultChannel
}

func (d *imageDownloader) fanout(add chan downloadListener, progress chan DownloadProgress, result chan error) {
	listeners := make([]downloadListener, 0, 1)

loop:
	for {
		select {
		case listener := <-add:
			{
				listeners = append(listeners, listener)
			}
		case val := <-progress:
			{
				for _, listener := range listeners {
					listener.progress <- val
				}
			}
		case val := <-result:
			{
				for _, listener := range listeners {
					listener.result <- val
				}

				break loop
			}
		}
	}

	for _, listener := range listeners {
		close(listener.progress)
		close(listener.result)
	}

	close(add)
	close(progress)
	close(result)
}

func (d *imageDownloader) execute(download *ongoingDownload) {
	err := download.execute(d)

	// writing to the result channel is synchronized to ensure that it doesn't happen in the middle of adding a new listener
	d.mu.Lock()
	defer d.mu.Unlock()

	download.resultChannel <- err
	delete(d.currentDownloads, download.hash)
}

func (d *ongoingDownload) execute(imageDownloader *imageDownloader) error {
	switch d.type_ {
	case OciDownload:
		if err := d.downloadOciImage(imageDownloader); err != nil {
			return fmt.Errorf("downloading oci image: %w", err)
		}
		return nil

	case ImageDownload:
		if err := d.downloadImage(imageDownloader); err != nil {
			return fmt.Errorf("downloading image: %w", err)
		}
		return nil

	case KernelDownload:
		if err := d.downloadKernel(imageDownloader); err != nil {
			return fmt.Errorf("downloading kernel: %w", err)
		}
		return nil

	case OciConvert:
		if err := d.convertOci(imageDownloader); err != nil {
			return fmt.Errorf("converting oci image: %w", err)
		}
		return nil

	default:
		return fmt.Errorf("unknown download type: %s", d.type_)
	}
}

func (d *ongoingDownload) convertOci(imageDownloader *imageDownloader) error {
	imageRef, err := download.ParseImageRef(d.url)
	if err != nil {
		return fmt.Errorf("parsing oci image ref: %w", err)
	}

	fmt.Printf("Converting image %q\n", imageRef.String())

	imageHash := imageRef.Hash()

	// check if exists
	completedMarkerPath := path.Join(imageDownloader.convertedOciImageDirectory, imageHash, "completed")
	exists, err := files.Exists(completedMarkerPath)
	if err != nil {
		return fmt.Errorf("checking if image directory exists: %w", err)
	}

	if exists {
		return nil
	}

	// house keeping
	err = os.RemoveAll(path.Join(imageDownloader.convertedOciImageDirectory, imageHash))
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		return fmt.Errorf("removing existing image directory: %w", err)
	}

	err = os.MkdirAll(path.Join(imageDownloader.convertedOciImageDirectory, imageHash), 0755)
	if err != nil {
		return fmt.Errorf("creating image directory: %w", err)
	}

	// prepare untar
	tmpPath := path.Join(imageDownloader.convertedOciImageDirectory, imageHash, "tmp")
	err = os.MkdirAll(tmpPath, 0755)
	if err != nil {
		return fmt.Errorf("creating temp directory: %w", err)
	}

	manifestFile, err := os.Open(path.Join(imageDownloader.ociStorageDirectory, imageHash, "manifest.json"))
	if err != nil {
		return fmt.Errorf("opening manifest file: %w", err)
	}
	defer manifestFile.Close()

	var manifest v1.Manifest
	err = json.NewDecoder(manifestFile).Decode(&manifest)
	if err != nil {
		return fmt.Errorf("decoding manifest: %w", err)
	}

	// untar layers
	for _, layer := range manifest.Layers {
		layerFilePath := path.Join(imageDownloader.ociStorageDirectory, imageHash, layer.Digest.Hex())
		layerFile, err := os.Open(layerFilePath)
		if err != nil {
			return fmt.Errorf("opening oci layer file: %w", err)
		}
		defer layerFile.Close()

		err = archive.Untar(tmpPath, layerFile)
		if err != nil {
			return fmt.Errorf("untarring oci layer file: %w", err)
		}
	}

	// calculate image size
	imageSize, err := dirSize(tmpPath)
	if err != nil {
		return fmt.Errorf("calculating image size: %w", err)
	}

	imageSize = imageSize * 13 / 10 // add 30% overhead

	const round = int64(256 * 1024 * 1024)              // 256MiB
	imageSize = (imageSize + round - 1) / round * round // round up to the nearest 256MiB

	imageSize = max(imageSize, 2*1024*1024*1024) // use at least 2GiB

	// create fs and mount
	mntPath := path.Join(imageDownloader.convertedOciImageDirectory, imageHash, "mnt")
	err = os.MkdirAll(mntPath, 0755)
	if err != nil {
		return fmt.Errorf("creating mount directory: %w", err)
	}

	f, err := os.OpenFile(path.Join(imageDownloader.convertedOciImageDirectory, imageHash, "ext4.img"), os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("opening ext4 image file: %w", err)
	}
	defer func() { _ = f.Close() }()

	err = f.Truncate(imageSize)
	if err != nil {
		return fmt.Errorf("truncating ext4 image file: %w", err)
	}

	err = f.Close()
	if err != nil {
		return fmt.Errorf("closing ext4 image file: %w", err)
	}

	err = run("mkfs.ext4", "-F", "-m", "0", path.Join(imageDownloader.convertedOciImageDirectory, imageHash, "ext4.img"))
	if err != nil {
		return fmt.Errorf("creating ext4 filesystem: %w", err)
	}

	err = run("mount", "-o", "loop", path.Join(imageDownloader.convertedOciImageDirectory, imageHash, "ext4.img"), mntPath)
	if err != nil {
		return fmt.Errorf("mounting ext4 filesystem: %w", err)
	}

	defer func() {
		err := unix.Unmount(mntPath, unix.MNT_DETACH)
		if err != nil {
			logging.Logger.Errorf("unmounting ext4 filesystem: %v\n", err)
		}

		err = os.Remove(mntPath)
		if err != nil {
			logging.Logger.Errorf("removing mount directory: %v\n", err)
		}
	}()

	err = os.CopyFS(mntPath, os.DirFS(tmpPath))
	if err != nil {
		return fmt.Errorf("copying temp directory to mount directory: %w", err)
	}

	err = os.WriteFile(completedMarkerPath, []byte{}, 0644)
	if err != nil {
		return fmt.Errorf("writing completed marker: %w", err)
	}

	err = os.RemoveAll(tmpPath)
	if err != nil {
		return fmt.Errorf("removing temp directory: %w", err)
	}

	return nil
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("running %s: %w", name, err)
	}

	return nil
}

func dirSize(path string) (int64, error) {
	var size int64
	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return err
	})
	return size, err
}

func (d *ongoingDownload) downloadOciImage(imageDownloader *imageDownloader) error {
	imageRef, err := download.ParseImageRef(d.url)
	if err != nil {
		return fmt.Errorf("parsing oci image ref: %w", err)
	}

	fmt.Printf("Downloading image %q\n", imageRef.String())

	imageHash := imageRef.Hash()

	completedMarkerPath := path.Join(imageDownloader.ociStorageDirectory, imageHash, "completed")
	exists, err := files.Exists(completedMarkerPath)
	if err != nil {
		return fmt.Errorf("checking if image directory exists: %w", err)
	}

	if exists {
		return nil
	}

	err = os.RemoveAll(path.Join(imageDownloader.ociStorageDirectory, imageHash))
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		return fmt.Errorf("removing existing image directory: %w", err)
	}

	err = os.MkdirAll(path.Join(imageDownloader.ociStorageDirectory, imageHash), 0755)
	if err != nil {
		return fmt.Errorf("creating image directory: %w", err)
	}

	downloadSession, err := download.NewSession(imageRef)
	if err != nil {
		return fmt.Errorf("creating download session: %w", err)
	}

	manifest, err := downloadSession.FetchManifest()
	if err != nil {
		return fmt.Errorf("fetching manifest: %w", err)
	}

	manifestFile, err := os.Create(path.Join(imageDownloader.ociStorageDirectory, imageHash, "manifest.json"))
	if err != nil {
		return fmt.Errorf("creating manifest file: %w", err)
	}
	defer manifestFile.Close()

	err = json.NewEncoder(manifestFile).Encode(manifest)
	if err != nil {
		return fmt.Errorf("encoding manifest: %w", err)
	}

	config, err := downloadSession.FetchConfig(manifest.Config.Digest)
	if err != nil {
		return fmt.Errorf("fetching config: %w", err)
	}

	configFile, err := os.Create(path.Join(imageDownloader.ociStorageDirectory, imageHash, "config.json"))
	if err != nil {
		return fmt.Errorf("creating config file: %w", err)
	}
	defer configFile.Close()

	err = json.NewEncoder(configFile).Encode(config)
	if err != nil {
		return fmt.Errorf("encoding config: %w", err)
	}

	for _, layer := range manifest.Layers {
		layerReadCloser, err := downloadSession.FetchLayer(layer.Digest, layer.MediaType)
		if err != nil {
			return fmt.Errorf("fetching layer %q: %w", layer.Digest.Hex(), err)
		}
		defer layerReadCloser.Close()

		layerPath := path.Join(imageDownloader.ociStorageDirectory, imageHash, layer.Digest.Hex())
		err = os.MkdirAll(path.Dir(layerPath), 0755)
		if err != nil {
			return fmt.Errorf("creating layer directory: %w", err)
		}

		layerFile, err := os.Create(layerPath)
		if err != nil {
			return fmt.Errorf("creating layer file: %w", err)
		}
		defer layerFile.Close()

		_, err = io.Copy(layerFile, layerReadCloser)
		if err != nil {
			return fmt.Errorf("copying layer data: %w", err)
		}
	}

	err = os.WriteFile(completedMarkerPath, []byte{}, 0644)
	if err != nil {
		return fmt.Errorf("writing completed marker: %w", err)
	}

	return nil
}

func (d *ongoingDownload) downloadKernel(imageDownloader *imageDownloader) error {
	sum256 := sha256.Sum256([]byte(d.url))

	return d.downloadSingleFile(
		imageDownloader,
		path.Join(imageDownloader.kernelStorageDirectory, fmt.Sprintf("%x.kernel", sum256)),
	)
}

func (d *ongoingDownload) downloadImage(imageDownloader *imageDownloader) error {
	return d.downloadSingleFile(
		imageDownloader,
		path.Join(imageDownloader.storageDirectory, d.hash+".qcow2"),
	)
}

func (d *ongoingDownload) downloadSingleFile(
	imageDownloader *imageDownloader,
	outputPath string,
) error {
	exists, err := files.Exists(outputPath)
	if err != nil {
		return fmt.Errorf("checking if image exists: %w", err)
	}

	if exists {
		return nil
	}

	tempFile, err := os.CreateTemp(imageDownloader.tempStorageDirectory, fmt.Sprintf("*-%s.tmp", d.type_))
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}

	logging.Logger.Debugf("Downloading %s to %s\n", d.url, tempFile.Name())

	//goland:noinspection GoUnhandledErrorResult
	defer tempFile.Close()

	resp, err := http.Get(d.url)
	if err != nil {
		return fmt.Errorf("requesting image url: %w", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer resp.Body.Close()

	writers := []io.Writer{tempFile}
	progress := &progressWriter{
		total:    resp.ContentLength,
		download: d,
	}
	writers = append(writers, progress)

	var hasher hash.Hash
	if d.hash != "" {
		hasher = sha256.New()
		writers = append(writers, hasher)
	}

	output := io.MultiWriter(writers...)

	_, err = io.Copy(output, resp.Body)
	if err != nil {
		return fmt.Errorf("downloading image: %w", err)
	}

	if d.hash != "" {
		calculatedHash := hex.EncodeToString(hasher.Sum(nil))

		if !strings.EqualFold(calculatedHash, d.hash) {
			return fmt.Errorf("downloaded image hash doesn't match expected hash, got %s but expected %s", calculatedHash, d.hash)
		}
	}

	err = tempFile.Sync()
	if err != nil {
		return fmt.Errorf("syncing temp file: %w", err)
	}

	err = tempFile.Close()
	if err != nil {
		return fmt.Errorf("closing temp file: %w", err)
	}

	logging.Logger.Infof("Downloaded %s\n", outputPath)
	err = os.Rename(tempFile.Name(), outputPath)
	if err != nil {
		return fmt.Errorf("renaming temp file: %w", err)
	}

	return nil
}
