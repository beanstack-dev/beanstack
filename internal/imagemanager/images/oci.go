package images

import (
	"beanstack/internal/imagemanager/config"
	"beanstack/oci/download"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"golang.org/x/sync/singleflight"
)

type OciImageRef struct {
	Source Source
}

type OciArtifact struct {
	Path string
}

type OciManager interface {
	EnsureExists(context.Context, *OciImageRef) (*OciArtifact, error)
}

var OciManagerInstance OciManager

func InitOci(c config.Config) {
	OciManagerInstance = &ociManager{
		storageDirectory: c.OciStorageDirectory,
	}
}

type ociManager struct {
	storageDirectory string
	sf               singleflight.Group
}

func (om *ociManager) EnsureExists(ctx context.Context, ref *OciImageRef) (*OciArtifact, error) {
	ctx = context.WithoutCancel(ctx)
	artifactDirectory := path.Join(om.storageDirectory, ref.Source.GetSourceType(), ref.Source.GetRefHash())

	res, err, _ := om.sf.Do(artifactDirectory, func() (any, error) {
		result := &OciArtifact{
			Path: artifactDirectory,
		}

		isCompleted, err := IsCompleted(artifactDirectory)
		if err != nil {
			return nil, fmt.Errorf("checking if oci exists: %w", err)
		}
		if isCompleted {
			return result, nil
		}

		_ = os.RemoveAll(artifactDirectory)
		err = os.MkdirAll(artifactDirectory, 0755)
		if err != nil {
			return nil, fmt.Errorf("creating artifact directory: %w", err)
		}

		switch src := ref.Source.(type) {
		case *LocalSource:
			err = om.materializeLocal(src, artifactDirectory)
			if err != nil {
				return nil, fmt.Errorf("materializing local source: %w", err)
			}

		case *OciSource:
			err = om.materializeOci(src, artifactDirectory)
			if err != nil {
				return nil, fmt.Errorf("materializing remote source: %w", err)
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
		return nil, fmt.Errorf("ensuring oci exists: %w", err)
	}

	return res.(*OciArtifact), nil
}

func (om *ociManager) materializeLocal(src *LocalSource, artifactDirectory string) error {
	err := os.CopyFS(artifactDirectory, os.DirFS(src.GetRef()))
	if err != nil {
		return fmt.Errorf("copying local source: %w", err)
	}

	return nil
}

func (om *ociManager) materializeOci(src *OciSource, artifactDirectory string) error {
	imageRef, err := download.ParseImageRef(src.GetRef())
	if err != nil {
		return fmt.Errorf("parsing oci image ref: %w", err)
	}

	downloadSession, err := download.NewSession(imageRef)
	if err != nil {
		return fmt.Errorf("creating download session: %w", err)
	}

	// manifest
	manifest, err := downloadSession.FetchManifest()
	if err != nil {
		return fmt.Errorf("fetching manifest: %w", err)
	}

	manifestFile, err := os.Create(path.Join(artifactDirectory, "manifest.json"))
	if err != nil {
		return fmt.Errorf("creating manifest file: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer manifestFile.Close()

	err = json.NewEncoder(manifestFile).Encode(manifest)
	if err != nil {
		return fmt.Errorf("encoding manifest: %w", err)
	}

	// config
	ociConfig, err := downloadSession.FetchConfig(manifest.Config.Digest)
	if err != nil {
		return fmt.Errorf("fetching config: %w", err)
	}

	configFile, err := os.Create(path.Join(artifactDirectory, "config.json"))
	if err != nil {
		return fmt.Errorf("creating config file: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer configFile.Close()

	err = json.NewEncoder(configFile).Encode(ociConfig)
	if err != nil {
		return fmt.Errorf("encoding config: %w", err)
	}

	// layers
	for _, layer := range manifest.Layers {
		err = om.materializeOciLayer(downloadSession, layer, artifactDirectory)
		if err != nil {
			return fmt.Errorf("materializing layer: %w", err)
		}
	}

	return nil
}

func (om *ociManager) materializeOciLayer(
	downloadSession *download.Session,
	layer v1.Descriptor,
	artifactDirectory string,
) error {
	layerReadCloser, err := downloadSession.FetchLayer(layer.Digest, layer.MediaType)
	if err != nil {
		return fmt.Errorf("fetching layer %q: %w", layer.Digest.Hex(), err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer layerReadCloser.Close()

	layerPath := path.Join(artifactDirectory, layer.Digest.Hex())
	layerFile, err := os.Create(layerPath)
	if err != nil {
		return fmt.Errorf("creating layer file: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer layerFile.Close()

	_, err = io.Copy(layerFile, layerReadCloser)
	if err != nil {
		return fmt.Errorf("copying layer: %w", err)
	}

	return nil
}
