package images

import (
	"beanstack/internal/imagemanager/config"
	"beanstack/internal/utils/files"
	"context"
	"errors"
	"fmt"
	"os"
	"path"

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

func (om *ociManager) EnsureExists(ctx context.Context, image *OciImageRef) (*OciArtifact, error) {
	artifactPath := path.Join(om.storageDirectory, image.Source.GetSourceType(), image.Source.GetRefHash())

	res, err, _ := om.sf.Do(artifactPath, func() (any, error) {
		exists, err := files.Exists(artifactPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if exists {
			return &OciArtifact{
				Path: artifactPath,
			}, nil
		}

		switch image.Source.(type) {
		case *LocalSource:
			panic("not implemented")
		case *RemoteSource:
			panic("not implemented")
		default:
			return nil, fmt.Errorf("unimplemented source type: %T", image.Source)
		}
	})

	return res.(*OciArtifact), err
}
