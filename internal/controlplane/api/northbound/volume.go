package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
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
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	volumeId := uuid.MustParse(req.VolumeId)
	exists, err := dbContext.Volumes().Any(ctx, repositories.NewVolumeFilter().WithId(volumeId))
	if err != nil {
		return nil, fmt.Errorf("checking if volume exists: %w", err)
	}

	if exists {
		return nil, fmt.Errorf("volume already exists")
	}

	id, name, err := ParseIdAndName(req.VolumeId, req.Name)
	if err != nil {
		return nil, fmt.Errorf("parsing id and name: %w", err)
	}

	volume := repositories.NewVolume(id, name, req.Serial, req.DiskBytes)
	dbContext.Volumes().Insert(volume)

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

func (s *VolumeServiceServer) AttachVolume(ctx context.Context, req *northbound.AttachVolumeRequest) (*northbound.AttachVolumeResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	volumeId, err := identifierCache.VolumeId(ctx, req.VolumeIdentifier)
	if err != nil {
		return nil, fmt.Errorf("getting volume id: %w", err)
	}

	volume, err := dbContext.Volumes().First(ctx, repositories.NewVolumeFilter().WithId(volumeId))
	if err != nil {
		return nil, fmt.Errorf("getting volume: %w", err)
	}

	if volume.GetAttachedInstanceId() != nil {
		return nil, fmt.Errorf("volume already attached")
	}

	instanceId, err := identifierCache.InstanceId(ctx, req.InstanceIdentifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	volume.SetAttachedInstanceId(&instanceId)

	dbContext.Volumes().Update(volume)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileVM(instanceId)

	return &northbound.AttachVolumeResponse{}, nil
}

func (s *VolumeServiceServer) DetachVolume(ctx context.Context, req *northbound.DetachVolumeRequest) (*northbound.DetachVolumeResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	volumeId, err := identifierCache.VolumeId(ctx, req.VolumeIdentifier)
	if err != nil {
		return nil, fmt.Errorf("getting volume id: %w", err)
	}

	volume, err := dbContext.Volumes().First(ctx, repositories.NewVolumeFilter().WithId(volumeId))
	if err != nil {
		return nil, fmt.Errorf("getting volume: %w", err)
	}

	if volume.GetAttachedInstanceId() != nil {
		instanceId := *volume.GetAttachedInstanceId()
		volume.SetAttachedInstanceId(nil)

		dbContext.Volumes().Update(volume)

		err := dbContext.SaveChanges(ctx)
		if err != nil {
			return nil, fmt.Errorf("saving changes: %w", err)
		}

		r := ioc.GetDependency[reconciler.Reconciler](scope)
		r.ReconcileVM(instanceId)
	}

	return &northbound.DetachVolumeResponse{}, nil
}
