package images

import (
	"beanstack/internal/shared/logging"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"

	"beanstack/internal/utils/files"

	"go.podman.io/image/v5/copy"
	"go.podman.io/image/v5/signature"
	imageStorage "go.podman.io/image/v5/storage"
	"go.podman.io/image/v5/transports/alltransports"
	"go.podman.io/storage"
)

type ImageDownloader interface {
	// EnsureImageIsDownloaded starts goroutines to download the image, or wait for an in-progress download of the same image.
	// The first returned channel reports download progress, downloading blocks if the progress is not read.
	// The second returned channel only reports a single result, either an error value or nil.
	// after the second channel reports the result, both channels are closed and the goroutines exit.
	EnsureImageIsDownloaded(imageUrl string, imageHash string) (<-chan DownloadProgress, <-chan error)

	EnsureOciImageIsDownloaded(ociImageUrl string) (<-chan DownloadProgress, <-chan error)

	// CleanupTempDirectory empties the temporary storage directory without deleting the directory itself
	CleanupTempDirectory() error
}

type DownloadProgress struct {
	Current int64
	Total   int64
}

type imageDownloader struct {
	storageDirectory     string
	tempStorageDirectory string

	currentDownloads    map[string]*ongoingDownload
	currentOciDownloads map[string]*ongoingDownload
	mu                  sync.Mutex
	storeOpts           storage.StoreOptions
}

type downloadListener struct {
	progress chan DownloadProgress
	result   chan error
}

type downloadType string

const (
	OciDownload   downloadType = "oci"
	ImageDownload downloadType = "image"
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
	tempDirectory string,
	ociStorageDirectory string,
) ImageDownloader {
	storeOpts := storage.StoreOptions{
		GraphRoot: path.Join(ociStorageDirectory, "graph"),
		RunRoot:   path.Join(ociStorageDirectory, "run"),
	}

	return &imageDownloader{
		storageDirectory:     storageDirectory,
		tempStorageDirectory: tempDirectory,
		storeOpts:            storeOpts,
		currentDownloads:     make(map[string]*ongoingDownload),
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

func (d *imageDownloader) EnsureOciImageIsDownloaded(ociImageUrl string) (<-chan DownloadProgress, <-chan error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	progressChannel := make(chan DownloadProgress, 1)
	resultChannel := make(chan error, 1)

	download, ok := d.currentOciDownloads[ociImageUrl]

	if !ok {
		download = newOciDownload(ociImageUrl)
		d.currentDownloads[ociImageUrl] = download
		go d.fanout(download.addListenerChannel, download.progressChannel, download.resultChannel)
		go d.execute(download)
	}

	download.addListenerChannel <- downloadListener{
		progress: progressChannel,
		result:   resultChannel,
	}

	return progressChannel, resultChannel
}

func (d *imageDownloader) EnsureImageIsDownloaded(imageUrl string, imageHash string) (<-chan DownloadProgress, <-chan error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	progressChannel := make(chan DownloadProgress, 1)
	resultChannel := make(chan error, 1)

	download, ok := d.currentDownloads[imageHash]

	if !ok {
		download = newImageDownload(imageUrl, imageHash)
		d.currentDownloads[imageHash] = download
		go d.fanout(download.addListenerChannel, download.progressChannel, download.resultChannel)
		go d.execute(download)
	}

	download.addListenerChannel <- downloadListener{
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

	default:
		return fmt.Errorf("unknown download type: %s", d.type_)
	}
}

func (d *ongoingDownload) downloadOciImage(imageDownloader *imageDownloader) error {
	defaultPolicy, err := signature.DefaultPolicy(nil)
	if err != nil {
		panic(fmt.Errorf("getting default policy: %w", err))
	}

	logging.Logger.Infof("Downloading image %s", d.url)
	policyContext, err := signature.NewPolicyContext(defaultPolicy)
	if err != nil {
		panic(fmt.Errorf("creating policy context: %w", err))
	}

	logging.Logger.Infof("Downloading image %s", d.url)
	srcRef, err := alltransports.ParseImageName("docker://" + d.url)
	if err != nil {
		panic(fmt.Errorf("parsing image name: %w", err))
	}

	store, err := storage.GetStore(imageDownloader.storeOpts)
	if err != nil {
		logging.Logger.Panicf("opening oci storage: %v", err)
	}
	defer func() {
		_, shutdownErr := store.Shutdown(false)
		if shutdownErr != nil {
			logging.Logger.Errorf("shutdown oci storage: %v", shutdownErr)
		}
	}()

	logging.Logger.Infof("Downloading image %s", d.url)
	destRef, err := imageStorage.Transport.ParseStoreReference(store, d.url)
	if err != nil {
		panic(fmt.Errorf("parsing storage reference: %w", err))
	}

	logging.Logger.Infof("Downloading image %s, dest: %s, src: %s", d.url, destRef.StringWithinTransport(), srcRef.StringWithinTransport())
	_, err = copy.Image(context.TODO(), policyContext, destRef, srcRef, &copy.Options{})
	if err != nil {
		panic(fmt.Errorf("downloading oci image: %w", err))
	}
	logging.Logger.Infof("Downloaded image %s", d.url)
	return nil
}

func (d *ongoingDownload) downloadImage(imageDownloader *imageDownloader) error {
	outputPath := path.Join(imageDownloader.storageDirectory, d.hash+".qcow2")

	exists, err := files.Exists(outputPath)
	if err != nil {
		return fmt.Errorf("checking if image exists: %w", err)
	}

	if exists {
		return nil
	}

	tempFile, err := os.CreateTemp(imageDownloader.tempStorageDirectory, "*.qcow2")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer tempFile.Close()

	resp, err := http.Get(d.url)
	if err != nil {
		return fmt.Errorf("requesting image url: %w", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer resp.Body.Close()

	hasher := sha256.New()

	progress := &progressWriter{
		total:    resp.ContentLength,
		download: d,
	}

	output := io.MultiWriter(tempFile, hasher, progress)

	_, err = io.Copy(output, resp.Body)
	if err != nil {
		return fmt.Errorf("downloading image: %w", err)
	}

	calculatedHash := hex.EncodeToString(hasher.Sum(nil))

	if !strings.EqualFold(calculatedHash, d.hash) {
		return fmt.Errorf("downloaded image hash doesn't match expected hash, got %s but expected %s", calculatedHash, d.hash)
	}

	err = tempFile.Close()
	if err != nil {
		return fmt.Errorf("closing temp file: %w", err)
	}

	err = os.Rename(tempFile.Name(), outputPath)
	if err != nil {
		return fmt.Errorf("renaming temp file: %w", err)
	}

	return nil
}
