package services

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type IdentifierLookup interface {
	VolumeId(ctx context.Context, identifier string) (uuid.UUID, error)
	InstanceId(ctx context.Context, identifier string) (uuid.UUID, error)
	NetworkId(ctx context.Context, identifier string) (uuid.UUID, error)
	ImageId(ctx context.Context, identifier string) (uuid.UUID, error)
	PoolId(ctx context.Context, identifier string) (uuid.UUID, error)
	NodeId(ctx context.Context, identifier string) (uuid.UUID, error)
	VipId(ctx context.Context, identifier string) (uuid.UUID, error)
}

type dbIdentifierLookup struct {
	dbContext db.Context
}

func NewIdentifierLookup(dbContext db.Context) IdentifierLookup {
	return &dbIdentifierLookup{
		dbContext: dbContext,
	}
}

func (n *dbIdentifierLookup) VolumeId(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	volume, err := n.dbContext.Volumes().First(ctx, repositories.NewVolumeFilter().WithName(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting instance: %w", err)
	}

	return volume.GetId(), nil
}

func (n *dbIdentifierLookup) InstanceId(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	instance, err := n.dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithName(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting instance: %w", err)
	}

	return instance.GetId(), nil
}

func (n *dbIdentifierLookup) VipId(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	vip, err := n.dbContext.IpAddresses().First(ctx, repositories.NewIpAddressFilter().WithKind(repositories.IpAddressKindFloating).WithName(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting vip: %w", err)
	}

	return vip.GetId(), nil
}

func (n *dbIdentifierLookup) NetworkId(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	network, err := n.dbContext.Networks().First(ctx, repositories.NewNetworkFilter().WithName(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting network: %w", err)
	}

	return network.GetId(), nil
}

func (n *dbIdentifierLookup) PoolId(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	pool, err := n.dbContext.Pools().First(ctx, repositories.NewPoolFilter().WithName(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting pool: %w", err)
	}

	return pool.GetId(), nil
}

func (n *dbIdentifierLookup) NodeId(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	node, err := n.dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithMachineId(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting node: %w", err)
	}

	return node.GetId(), nil
}

func (n *dbIdentifierLookup) ImageId(ctx context.Context, identifier string) (uuid.UUID, error) {
	network, err := n.dbContext.Images().First(ctx, repositories.NewImageFilter().WithIdentifier(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting image %q: %w", identifier, err)
	}

	return network.GetId(), nil
}
