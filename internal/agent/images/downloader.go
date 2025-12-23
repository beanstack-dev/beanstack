package images

import (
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
)

type ImageDownloader interface {
	// EnsureImageIsDownloaded starts goroutines to download the image, or wait for an in-progress download of the same image.
	// The first returned channel reports download progress, downloading blocks if the progress is not read.
	// The second returned channel only reports a single result, either an error value or nil.
	// after the second channel reports the result, both channels are closed and the goroutines exit.
	EnsureImageIsDownloaded(imageUrl string, imageHash string) (<-chan DownloadProgress, <-chan error)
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

	currentDownloads map[string]*ongoingDownload
	mu               sync.Mutex
}

type downloadListener struct {
	progress chan DownloadProgress
	result   chan error
}

type ongoingDownload struct {
	url  string
	hash string

	addListenerChannel chan downloadListener
	progressChannel    chan DownloadProgress
	resultChannel      chan error
}

func NewDownloader(storageDirectory string, tempDirectory string) ImageDownloader {
	return &imageDownloader{
		storageDirectory:     storageDirectory,
		tempStorageDirectory: tempDirectory,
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

func (d *imageDownloader) EnsureImageIsDownloaded(imageUrl string, imageHash string) (<-chan DownloadProgress, <-chan error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	progressChannel := make(chan DownloadProgress, 1)
	resultChannel := make(chan error, 1)

	download, ok := d.currentDownloads[imageHash]

	if !ok {
		download = &ongoingDownload{
			url:                imageUrl,
			hash:               imageHash,
			addListenerChannel: make(chan downloadListener, 1),
			progressChannel:    make(chan DownloadProgress, 1),
			resultChannel:      make(chan error, 1),
		}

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
	err := func() error {
		outputPath := path.Join(d.storageDirectory, download.hash+".qcow2")

		exists, err := files.Exists(outputPath)
		if err != nil {
			return fmt.Errorf("checking if image exists: %w", err)
		}

		if exists {
			return nil
		}

		tempFile, err := os.CreateTemp(d.tempStorageDirectory, "*.qcow2")
		if err != nil {
			return fmt.Errorf("creating temp file: %w", err)
		}

		//goland:noinspection GoUnhandledErrorResult
		defer tempFile.Close()

		resp, err := http.Get(download.url)
		if err != nil {
			return fmt.Errorf("requesting image url: %w", err)
		}

		//goland:noinspection GoUnhandledErrorResult
		defer resp.Body.Close()

		hasher := sha256.New()

		progress := &progressWriter{
			total:    resp.ContentLength,
			download: download,
		}

		output := io.MultiWriter(tempFile, hasher, progress)

		_, err = io.Copy(output, resp.Body)
		if err != nil {
			return fmt.Errorf("downloading image: %w", err)
		}

		calculatedHash := hex.EncodeToString(hasher.Sum(nil))

		if !strings.EqualFold(calculatedHash, download.hash) {
			return fmt.Errorf("downloaded image hash doesn't match expected hash, got %s but expected %s", calculatedHash, download.hash)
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
	}()

	// writing to the result channel is synchronized to ensure that it doesn't happen in the middle of adding a new listener
	d.mu.Lock()
	defer d.mu.Unlock()

	download.resultChannel <- err
	delete(d.currentDownloads, download.hash)
}
