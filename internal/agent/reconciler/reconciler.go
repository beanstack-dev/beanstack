package reconciler

import (
	qemu "beanstack/api/qemumanager"
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/images"
	"context"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Reconciler interface {
	ReconcileVM(id uuid.UUID)
}

type runnerThingie struct {
	dbFactory             db.Factory
	downloader            images.ImageDownloader
	qemuManagerSocketPath string
}

func New(dbFactory db.Factory, downloader images.ImageDownloader, qemuManagerSocketPath string) Reconciler {
	return &runnerThingie{
		dbFactory:             dbFactory,
		downloader:            downloader,
		qemuManagerSocketPath: qemuManagerSocketPath,
	}
}

func (r *runnerThingie) ReconcileVM(id uuid.UUID) {
	go func() {
		err := r.reconcileVM(context.TODO(), id)
		if err != nil {
			// TODO: proper logging and reporting to control plane
			fmt.Printf("reconciling VM: %v", err)
		}

	}()
}

func (r *runnerThingie) reconcileVM(ctx context.Context, id uuid.UUID) error {
	dbContext, err := r.dbFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("getting instance %s from db: %w", id, err)
	}

	progress, result := r.downloader.EnsureImageIsDownloaded(instance.GetImageUrl(), instance.GetImageHash())

loop:
	for {
		select {
		case p := <-progress:
			{
				if p.Total > 0 {
					// TODO: report image download progress to controlplane
					fmt.Printf("download progress: %d/%d (%d%%)\n", p.Current, p.Total, p.Current*100/p.Total)
				}
			}
		case err := <-result:
			{
				if err != nil {
					return fmt.Errorf("downloading image: %w", err)
				}

				break loop
			}
		}
	}

	networks := make([]*qemu.NetworkAdapterInfo, 0, len(instance.GetNetworkOrder()))

	for _, adapterId := range instance.GetNetworkOrder() {
		adapter, err := dbContext.NetworkAdapters().Find(ctx, adapterId)
		if err != nil {
			return fmt.Errorf("getting network adapter %s from db: %w", adapterId, err)
		}

		network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
		if err != nil {
			return fmt.Errorf("getting network %s from db: %w", adapter.GetNetworkId(), err)
		}

		networks = append(networks, &qemu.NetworkAdapterInfo{
			AdapterName:      adapter.GetAdapterName(),
			MacAddress:       adapter.GetMacAddress(),
			Vni:              uint32(network.GetVni()),
			BridgeName:       network.GetBridgeName(),
			VxlanAdapterName: network.GetVxlanAdapterName(),
		})

	}

	conn, err := grpc.NewClient("unix:"+r.qemuManagerSocketPath, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}

	client := qemu.NewQemuServiceClient(conn)

	_, err = client.ReconcileVM(ctx, &qemu.ReconcileVMRequest{
		Id: instance.GetId().String(),
		Spec: &types.MachineSpec{
			CpuCores:  instance.GetCpuCount(),
			RamBytes:  instance.GetRamBytes(),
			DiskBytes: instance.GetDiskBytes(),
		},
		ImageId:  instance.GetImageHash(),
		Networks: networks,
		State:    string(instance.GetState()),
	})

	if err != nil {
		return err
	}

	return nil
}
