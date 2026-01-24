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
	"path/filepath"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"

	"archive/tar"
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

	// #######################################################

	prepareContainerDir(url, "test")

	return
}

func prepareContainerDir(url string, name string) {
	imageRef, err := download.ParseImageRef(url)
	if err != nil {
		panic(fmt.Errorf("parsing oci image ref: %w", err))
	}

	hash := imageRef.Hash()

	ociStorageDirectory := "storage"
	ociRunDirectory := "containers"

	storagePath := path.Join(ociStorageDirectory, hash)
	containerPath := path.Join(ociRunDirectory, name)

	err = os.RemoveAll(containerPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		panic(fmt.Errorf("removing existing container directory: %w", err))
	}
	err = os.MkdirAll(containerPath, 0755)
	if err != nil {
		panic(fmt.Errorf("creating container directory: %w", err))
	}

	err = os.CopyFS(containerPath, os.DirFS(storagePath))
	if err != nil {
		panic(fmt.Errorf("copying image to container directory: %w", err))
	}

	manifestFile, err := os.Open(path.Join(storagePath, "manifest.json"))
	if err != nil {
		panic(fmt.Errorf("opening manifest file: %w", err))
	}
	defer manifestFile.Close()

	var manifest v1.Manifest
	err = json.NewDecoder(manifestFile).Decode(&manifest)
	if err != nil {
		panic(fmt.Errorf("decoding manifest: %w", err))
	}

	for _, layer := range manifest.Layers {
		layerDirPath := path.Join(containerPath, "layers", layer.Digest.String())
		err = os.MkdirAll(layerDirPath, 0755)
		if err != nil {
			panic(fmt.Errorf("creating layer directory: %w", err))
		}

		tarFile, err := os.Open(path.Join(containerPath, layer.Digest.String()))
		if err != nil {
			panic(fmt.Errorf("opening layer tar file: %w", err))
		}
		defer tarFile.Close()

		err = Untar(layerDirPath, tarFile)
		if err != nil {
			panic(fmt.Errorf("untarring layer tar file: %w", err))
		}

		err = os.Remove(path.Join(containerPath, layer.Digest.String()))
		if err != nil {
			panic(fmt.Errorf("removing layer tar file: %w", err))
		}
	}
}

func Untar(dst string, r io.Reader) error {
	tr := tar.NewReader(r)

	for {
		header, err := tr.Next()

		switch {

		// if no more files are found return
		case err == io.EOF:
			return nil

		// return any other error
		case err != nil:
			return err

		// if the header is nil, just skip it (not sure how this happens)
		case header == nil:
			continue
		}

		// the target location where the dir/file should be created
		target := filepath.Join(dst, header.Name)

		// the following switch could also be done using fi.Mode(), not sure if there
		// a benefit of using one vs. the other.
		// fi := header.FileInfo()

		// check the file type
		switch header.Typeflag {

		// if its a dir and it doesn't exist create it
		case tar.TypeDir:
			if _, err := os.Stat(target); err != nil {
				if err := os.MkdirAll(target, 0755); err != nil {
					return err
				}
			}

		// if it's a file create it
		case tar.TypeReg:
			f, err := os.OpenFile(target, os.O_CREATE|os.O_RDWR, os.FileMode(header.Mode))
			if err != nil {
				return err
			}

			// copy over contents
			if _, err := io.Copy(f, tr); err != nil {
				return err
			}

			// manually close here after each file operation; defering would cause each file close
			// to wait until all operations have completed.
			_ = f.Close()
		}
	}
}
