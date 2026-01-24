package main

import (
	"beanstack/internal/utils/files"
	"beanstack/oci/download"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
)

func main() {
	redownload := true
	ociStorageDirectory := "storage"
	url := "docker.io/library/alpine:latest"

	imageRef, err := download.ParseImageRef(url)
	if err != nil {
		panic(fmt.Errorf("parsing oci image ref: %w", err))
	}

	fmt.Printf("Downloading image %q\n", imageRef.String())

	hash := imageRef.Hash()

	if redownload {
		_ = os.RemoveAll(path.Join(ociStorageDirectory, hash))
	}

	completedMarkerPath := path.Join(ociStorageDirectory, hash, "completed")
	exists, err := files.Exists(completedMarkerPath)
	if err != nil {
		panic(fmt.Errorf("checking if image directory exists: %w", err))
	}

	if exists {
		fmt.Println("Image already downloaded")
		return
	}

	err = os.RemoveAll(path.Join(ociStorageDirectory, hash))
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		panic(fmt.Errorf("removing existing image directory: %w", err))
	}

	err = os.MkdirAll(path.Join(ociStorageDirectory, hash), 0755)
	if err != nil {
		panic(fmt.Errorf("creating image directory: %w", err))
	}

	downloadSession, err := download.NewSession(imageRef)
	if err != nil {
		panic(fmt.Errorf("creating download session: %w", err))
	}

	manifest, err := downloadSession.FetchManifest()
	if err != nil {
		panic(fmt.Errorf("fetching manifest: %w", err))
	}

	manifestFile, err := os.Create(path.Join(ociStorageDirectory, hash, "manifest.json"))
	if err != nil {
		panic(fmt.Errorf("creating manifest file: %w", err))
	}
	defer manifestFile.Close()

	err = json.NewEncoder(manifestFile).Encode(manifest)
	if err != nil {
		panic(fmt.Errorf("encoding manifest: %w", err))
	}

	config, err := downloadSession.FetchConfig(manifest.Config.Digest)
	if err != nil {
		panic(fmt.Errorf("fetching config: %w", err))
	}

	configFile, err := os.Create(path.Join(ociStorageDirectory, hash, "config.json"))
	if err != nil {
		panic(fmt.Errorf("creating config file: %w", err))
	}
	defer configFile.Close()

	err = json.NewEncoder(configFile).Encode(config)
	if err != nil {
		panic(fmt.Errorf("encoding config: %w", err))
	}

	for _, layer := range manifest.Layers {
		layerReadCloser, err := downloadSession.FetchLayer(layer.Digest, layer.MediaType)
		if err != nil {
			panic(fmt.Errorf("fetching layer %q: %w", layer.Digest.String(), err))
		}
		defer layerReadCloser.Close()

		layerPath := path.Join(ociStorageDirectory, hash, layer.Digest.String())
		err = os.MkdirAll(path.Dir(layerPath), 0755)
		if err != nil {
			panic(fmt.Errorf("creating layer directory: %w", err))
		}

		layerFile, err := os.Create(layerPath)
		if err != nil {
			panic(fmt.Errorf("creating layer file: %w", err))
		}
		defer layerFile.Close()

		_, err = io.Copy(layerFile, layerReadCloser)
		if err != nil {
			panic(fmt.Errorf("copying layer data: %w", err))
		}
	}

	err = os.WriteFile(completedMarkerPath, []byte{}, 0644)
	if err != nil {
		panic(fmt.Errorf("writing completed marker: %w", err))
	}

	fmt.Println("Image downloaded successfully")
	return
}
