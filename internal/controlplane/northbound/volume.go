package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"github.com/ceph/go-ceph/rados"
	"github.com/ceph/go-ceph/rbd"
	"github.com/google/uuid"
)

type VolumeServiceServer struct {
	northbound.UnimplementedVolumeServiceServer
}

func NewVolumeServiceServer() *VolumeServiceServer {
	return &VolumeServiceServer{}
}

func (s *VolumeServiceServer) CreateVolume(ctx context.Context, req *northbound.CreateVolumeRequest) (*northbound.CreateVolumeResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	volumeId := uuid.MustParse(req.VolumeId)
	exists, err := dbContext.Volumes().Any(ctx, repositories.NewVolumeFilter().WithId(volumeId))
	if err != nil {
		return nil, fmt.Errorf("checking if volume exists: %w", err)
	}

	if exists {
		return nil, fmt.Errorf("volume already exists")
	}

	volume := repositories.NewVolume(volumeId, req.DiskBytes)
	err = dbContext.Volumes().Insert(ctx, volume)
	if err != nil {
		return nil, fmt.Errorf("inserting volume: %w", err)
	}

	radosConn, err := rados.NewConn()
	if err != nil {
		return nil, fmt.Errorf("creating rados connection: %w", err)
	}

	if config.C.CephConfigPath != "" {
		err = radosConn.ReadConfigFile(config.C.CephConfigPath)
	} else {
		err = radosConn.ReadDefaultConfigFile()
	}
	if err != nil {
		return nil, fmt.Errorf("reading ceph config: %w", err)
	}

	err = radosConn.Connect()
	if err != nil {
		return nil, fmt.Errorf("connecting to rados: %w", err)
	}

	defer radosConn.Shutdown()

	ioContext, err := radosConn.OpenIOContext("dev")
	if err != nil {
		return nil, fmt.Errorf("opening io context: %w", err)
	}

	//goland:noinspection GoResourceLeak rbd.Create does not open the image it returns
	image, err := rbd.Create(ioContext, req.VolumeId, req.DiskBytes, 0)
	if err != nil {
		return nil, fmt.Errorf("creating volume: %w", err)
	}

	defer utils.IgnoreError(image.Close)

	return &northbound.CreateVolumeResponse{}, nil
}
