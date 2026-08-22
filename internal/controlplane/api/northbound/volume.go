package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"github.com/ceph/go-ceph/rados"
	"github.com/ceph/go-ceph/rbd"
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

	id, name, err := ParseIdAndName(req.Id, req.Name)
	if err != nil {
		return nil, fmt.Errorf("parsing id and name: %w", err)
	}
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", id))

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
	image, err := rbd.Create(ioContext, req.Id, req.DiskBytes, 0)
	if err != nil {
		return nil, fmt.Errorf("creating volume: %w", err)
	}

	defer utils.IgnoreError(image.Close)

	return &northbound.CreateVolumeResponse{
		Id: volume.GetId().String(),
	}, nil
}

func (s *VolumeServiceServer) AttachVolume(ctx context.Context, req *northbound.AttachVolumeRequest) (*northbound.AttachVolumeResponse, error) {
	//scope := interceptors.GetScope(ctx)
	//dbFactory := ioc.GetDependency[db.Factory](scope)
	//
	//dbContext, err := dbFactory.NewContext(ctx)
	//if err != nil {
	//	return nil, fmt.Errorf("creating db context: %w", err)
	//}
	//
	//identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	//volumeId, err := identifierCache.VolumeId(ctx, req.VolumeIdentifier)
	//if err != nil {
	//	return nil, fmt.Errorf("getting volume id: %w", err)
	//}
	//
	//volume, err := dbContext.Volumes().First(ctx, repositories.NewVolumeFilter().WithId(volumeId))
	//if err != nil {
	//	return nil, fmt.Errorf("getting volume: %w", err)
	//}
	//
	//if volume.GetAttachedInstanceId() != nil {
	//	return nil, fmt.Errorf("volume already attached")
	//}
	//
	//instanceId, err := identifierCache.InstanceId(ctx, req.InstanceIdentifier)
	//if err != nil {
	//	return nil, fmt.Errorf("getting instance id: %w", err)
	//}
	//
	//volume.SetAttachedInstanceId(&instanceId)
	//
	//dbContext.Volumes().Update(volume)
	//
	//err = dbContext.SaveChanges(ctx)
	//if err != nil {
	//	return nil, fmt.Errorf("saving changes: %w", err)
	//}
	//
	//r := ioc.GetDependency[reconciler.Reconciler](scope)
	//r.ReconcileInstance(instanceId)

	return &northbound.AttachVolumeResponse{}, nil
}

func (s *VolumeServiceServer) DetachVolume(ctx context.Context, req *northbound.DetachVolumeRequest) (*northbound.DetachVolumeResponse, error) {
	//scope := interceptors.GetScope(ctx)
	//dbFactory := ioc.GetDependency[db.Factory](scope)
	//
	//dbContext, err := dbFactory.NewContext(ctx)
	//if err != nil {
	//	return nil, fmt.Errorf("creating db context: %w", err)
	//}
	//
	//identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	//volumeId, err := identifierCache.VolumeId(ctx, req.VolumeIdentifier)
	//if err != nil {
	//	return nil, fmt.Errorf("getting volume id: %w", err)
	//}
	//
	//volume, err := dbContext.Volumes().First(ctx, repositories.NewVolumeFilter().WithId(volumeId))
	//if err != nil {
	//	return nil, fmt.Errorf("getting volume: %w", err)
	//}
	//
	//if volume.GetAttachedInstanceId() != nil {
	//	instanceId := *volume.GetAttachedInstanceId()
	//	volume.SetAttachedInstanceId(nil)
	//
	//	dbContext.Volumes().Update(volume)
	//
	//	err := dbContext.SaveChanges(ctx)
	//	if err != nil {
	//		return nil, fmt.Errorf("saving changes: %w", err)
	//	}
	//
	//	r := ioc.GetDependency[reconciler.Reconciler](scope)
	//	r.ReconcileInstance(instanceId)
	//}

	return &northbound.DetachVolumeResponse{}, nil
}
