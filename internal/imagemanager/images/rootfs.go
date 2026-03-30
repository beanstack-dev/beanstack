package images

import (
	"beanstack/internal/imagemanager/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/files"
	"beanstack/oci/archive"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"golang.org/x/sync/singleflight"
	"golang.org/x/sys/unix"
)

type RootFsRef struct {
	Source Source
}

type RootFsArtifact struct {
	Path string
}

type RootFsManager interface {
	EnsureExists(ctx context.Context, ref *RootFsRef) (*RootFsArtifact, error)
}

var RootFsManagerInstance RootFsManager

func InitRootFs(c config.Config) {
	RootFsManagerInstance = &rootFsManager{
		storageDirectory: c.RootFsStorageDirectory,
	}
}

type rootFsManager struct {
	storageDirectory string
	sf               singleflight.Group
}

func (rm *rootFsManager) EnsureExists(ctx context.Context, ref *RootFsRef) (*RootFsArtifact, error) {
	ctx = context.WithoutCancel(ctx)
	artifactDirectory := path.Join(rm.storageDirectory, ref.Source.GetSourceType(), ref.Source.GetRefHash())

	res, err, _ := rm.sf.Do(artifactDirectory, func() (any, error) {
		result := &RootFsArtifact{
			Path: path.Join(artifactDirectory, "ext4.img"),
		}

		exists, err := files.Exists(path.Join(artifactDirectory, "completed.marker"))
		if err != nil {
			return nil, fmt.Errorf("checking if rootfs exists: %w", err)
		}
		if exists {
			return result, nil
		}

		_ = os.RemoveAll(artifactDirectory)
		err = os.MkdirAll(artifactDirectory, 0755)
		if err != nil {
			return nil, fmt.Errorf("creating artifact directory: %w", err)
		}

		switch src := ref.Source.(type) {
		case *LocalSource:
			err = rm.materializeLocal(src, artifactDirectory)
			if err != nil {
				return nil, fmt.Errorf("materializing local source: %w", err)
			}

		case *RemoteSource:
			err = rm.materializeRemote(src, artifactDirectory)
			if err != nil {
				return nil, fmt.Errorf("materializing remote source: %w", err)
			}

		case *OciSource:
			err = rm.materializeOci(src, artifactDirectory)
			if err != nil {
				return nil, fmt.Errorf("materializing oci source: %w", err)
			}

		default:
			return nil, fmt.Errorf("unimplemented source type: %T", ref.Source)
		}

		err = MarkCompleted(artifactDirectory, ref.Source)
		if err != nil {
			return nil, fmt.Errorf("marking artifact as completed: %w", err)
		}

		return result, nil
	})
	if err != nil {
		return nil, fmt.Errorf("ensuring rootfs exists: %w", err)
	}

	return res.(*RootFsArtifact), nil
}

func (rm *rootFsManager) materializeLocal(src *LocalSource, artifactDirectory string) error {
	err := files.Copy(src.path, path.Join(artifactDirectory, "ext4.img"))
	if err != nil {
		return fmt.Errorf("copying local source: %w", err)
	}

	return nil
}

func (rm *rootFsManager) materializeRemote(src *RemoteSource, artiactDirectory string) error {
	err := downloadSingleFile(context.Background(), src, artiactDirectory, "ext4.img")
	if err != nil {
		return fmt.Errorf("downloading rootfs: %w", err)
	}

	return nil
}

func (rm *rootFsManager) materializeOci(src *OciSource, artifactDirectory string) (err error) {
	// prepare untar
	tmpPath := path.Join(artifactDirectory, "tmp")
	err = os.Mkdir(tmpPath, 0755)
	if err != nil {
		return fmt.Errorf("creating tmp directory: %w", err)
	}

	// read oci manifest
	manifestFile, err := os.Open(path.Join(src.GetRef(), "manifest.json"))
	if err != nil {
		return fmt.Errorf("opening manifest file: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer manifestFile.Close()

	var manifest v1.Manifest
	err = json.NewDecoder(manifestFile).Decode(&manifest)
	if err != nil {
		return fmt.Errorf("decoding manifest: %w", err)
	}

	// untar layers
	for _, layer := range manifest.Layers {
		err = rm.untarLayer(layer, src, artifactDirectory)
		if err != nil {
			return fmt.Errorf("untarring layer: %w", err)
		}
	}

	// create fs
	fsSize, err := rm.calculateImageSize(tmpPath)
	if err != nil {
		return fmt.Errorf("calculating fs size: %w", err)
	}

	imagePath := path.Join(artifactDirectory, "ext4.img")
	err = rm.createExt4Image(imagePath, fsSize)
	if err != nil {
		return fmt.Errorf("creating ext4 image: %w", err)
	}

	// mount and copy files
	mntPath := path.Join(artifactDirectory, "mnt")
	err = os.Mkdir(mntPath, 0755)
	if err != nil {
		return fmt.Errorf("creating mount directory: %w", err)
	}

	err = run("mount", "-o", "loop", imagePath, mntPath)
	if err != nil {
		return fmt.Errorf("mounting ext4 filesystem: %w", err)
	}

	defer func() {
		err = unix.Unmount(mntPath, unix.MNT_DETACH)
		if err != nil {
			logging.Logger.Errorf("unmounting ext4 filesystem: %v\n", err)
			return
		}

		err = os.Remove(mntPath)
		if err != nil {
			logging.Logger.Errorf("removing mount directory: %v\n", err)
			return
		}
	}()

	err = os.CopyFS(mntPath, os.DirFS(tmpPath))
	if err != nil {
		return fmt.Errorf("copying files from mount: %w", err)
	}

	err = os.RemoveAll(tmpPath)
	if err != nil {
		return fmt.Errorf("removing tmp directory: %w", err)
	}

	return nil
}

func (rm *rootFsManager) createExt4Image(imagePath string, imageSize int64) error {
	f, err := os.OpenFile(imagePath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("opening ext4 image file: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer f.Close()

	err = f.Truncate(imageSize)
	if err != nil {
		return fmt.Errorf("truncating ext4 image file: %w", err)
	}

	err = f.Close()
	if err != nil {
		return fmt.Errorf("closing ext4 image file: %w", err)
	}

	err = run("mkfs.ext4", "-F", "-m", "0", imagePath)
	if err != nil {
		return fmt.Errorf("creating ext4 filesystem: %w", err)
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

func (rm *rootFsManager) calculateImageSize(path string) (int64, error) {
	imageSize, err := dirSize(path)
	if err != nil {
		return 0, fmt.Errorf("calculating image size: %w", err)
	}

	imageSize = imageSize * 13 / 10 // add 30% overhead

	const round = int64(256 * 1024 * 1024)              // 256MiB
	imageSize = (imageSize + round - 1) / round * round // round up to the nearest 256MiB

	imageSize = max(imageSize, 2*1024*1024*1024) // use at least 2GiB

	return imageSize, nil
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

func (rm *rootFsManager) untarLayer(layer v1.Descriptor, src *OciSource, artifactDirectory string) error {
	layerFilePath := path.Join(src.GetRef(), layer.Digest.Hex())
	layerFile, err := os.Open(layerFilePath)
	if err != nil {
		return fmt.Errorf("opening layer file: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer layerFile.Close()

	err = archive.Untar(path.Join(artifactDirectory, "tmp"), layerFile)
	if err != nil {
		return fmt.Errorf("untarring layer: %w", err)
	}

	return nil
}
