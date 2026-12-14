package services

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

type IdentifierLookup interface {
	VolumeID(ctx context.Context, identifier string) (uuid.UUID, error)
	InstanceID(ctx context.Context, identifier string) (uuid.UUID, error)
	NetworkID(ctx context.Context, identifier string) (uuid.UUID, error)
	ImageID(ctx context.Context, identifier string) (uuid.UUID, error)
	PoolID(ctx context.Context, identifier string) (uuid.UUID, error)
	NodeID(ctx context.Context, identifier string) (uuid.UUID, error)
	VipID(ctx context.Context, identifier string) (uuid.UUID, error)
}

type dbIdentifierLookup struct {
	dbContext db.Context
}

func NewIdentifierLookup(dbContext db.Context) IdentifierLookup {
	return &dbIdentifierLookup{
		dbContext: dbContext,
	}
}

func (n *dbIdentifierLookup) VolumeID(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	volume, err := n.dbContext.Volumes().First(ctx, repositories.NewVolumeFilter().WithName(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting instance: %w", err)
	}

	return volume.GetID(), nil
}

func (n *dbIdentifierLookup) InstanceID(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	instance, err := n.dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithName(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting instance: %w", err)
	}

	return instance.GetID(), nil
}

func (n *dbIdentifierLookup) VipID(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	vip, err := n.dbContext.IPAddresses().First(ctx, repositories.NewIPAddressFilter().WithKind(models.IPAddressKindFloating).WithName(identifier))
	if errors.Is(err, models.ErrIPAddressNotFound) {
		return uuid.Nil, models.ErrVipNotFound
	}

	if err != nil {
		return uuid.Nil, fmt.Errorf("getting vip: %w", err)
	}

	return vip.GetID(), nil
}

func (n *dbIdentifierLookup) NetworkID(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	network, err := n.dbContext.Networks().First(ctx, repositories.NewNetworkFilter().WithName(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting network: %w", err)
	}

	return network.GetID(), nil
}

func (n *dbIdentifierLookup) PoolID(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	pool, err := n.dbContext.Pools().First(ctx, repositories.NewPoolFilter().WithName(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting pool: %w", err)
	}

	return pool.GetID(), nil
}

func (n *dbIdentifierLookup) NodeID(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	node, err := n.dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithMachineID(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting node: %w", err)
	}

	return node.GetID(), nil
}

func (n *dbIdentifierLookup) ImageID(ctx context.Context, identifier string) (uuid.UUID, error) {
	network, err := n.dbContext.Images().First(ctx, repositories.NewImageFilter().WithIdentifier(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting image %q: %w", identifier, err)
	}

	return network.GetID(), nil
}
