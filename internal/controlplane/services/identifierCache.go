package services

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"
)

type IdentifierCache interface {
	VolumeId(ctx context.Context, identifier string) (uuid.UUID, error)
	RemoveVolumeId(name string)

	InstanceId(ctx context.Context, identifier string) (uuid.UUID, error)
	RemoveInstanceId(name string)

	NetworkId(ctx context.Context, identifier string) (uuid.UUID, error)
	RemoveNetworkId(name string)
}

type identifierCache struct {
	dbContext   db.Context
	networkIds  cache
	volumeIds   cache
	instanceIds cache
}

type cache struct {
	ids map[string]uuid.UUID
	mu  sync.RWMutex
}

func NewIdentifierCache(dbContext db.Context) IdentifierCache {
	return &identifierCache{
		dbContext:   dbContext,
		networkIds:  cache{ids: make(map[string]uuid.UUID)},
		volumeIds:   cache{ids: make(map[string]uuid.UUID)},
		instanceIds: cache{ids: make(map[string]uuid.UUID)},
	}
}

func (n *identifierCache) VolumeId(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	n.volumeIds.mu.RLock()
	id, ok := n.volumeIds.ids[identifier]
	n.volumeIds.mu.RUnlock()
	if ok {
		return id, nil
	}

	volume, err := n.dbContext.Volumes().First(ctx, repositories.NewVolumeFilter().WithName(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting instance: %w", err)
	}

	n.volumeIds.mu.Lock()
	defer n.volumeIds.mu.Unlock()

	cacheHit, ok := n.volumeIds.ids[identifier]
	if ok {
		return cacheHit, nil
	}

	dbId := volume.GetId()
	n.volumeIds.ids[identifier] = dbId
	return dbId, nil
}

func (n *identifierCache) RemoveVolumeId(name string) {
	n.volumeIds.mu.Lock()
	defer n.volumeIds.mu.Unlock()

	delete(n.volumeIds.ids, name)
}

func (n *identifierCache) InstanceId(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	n.instanceIds.mu.RLock()
	id, ok := n.instanceIds.ids[identifier]
	n.instanceIds.mu.RUnlock()
	if ok {
		return id, nil
	}

	instance, err := n.dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithName(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting instance: %w", err)
	}

	n.instanceIds.mu.Lock()
	defer n.instanceIds.mu.Unlock()

	cacheHit, ok := n.instanceIds.ids[identifier]
	if ok {
		return cacheHit, nil
	}

	dbId := instance.GetId()
	n.instanceIds.ids[identifier] = dbId
	return dbId, nil
}

func (n *identifierCache) RemoveInstanceId(name string) {
	n.instanceIds.mu.Lock()
	defer n.instanceIds.mu.Unlock()

	delete(n.instanceIds.ids, name)
}

func (n *identifierCache) NetworkId(ctx context.Context, identifier string) (uuid.UUID, error) {
	id, err := uuid.Parse(identifier)
	if err == nil {
		return id, nil
	}

	n.networkIds.mu.RLock()
	id, ok := n.networkIds.ids[identifier]
	n.networkIds.mu.RUnlock()
	if ok {
		return id, nil
	}

	network, err := n.dbContext.Networks().First(ctx, repositories.NewNetworkFilter().WithName(identifier))
	if err != nil {
		return uuid.Nil, fmt.Errorf("getting network: %w", err)
	}

	n.networkIds.mu.Lock()
	defer n.networkIds.mu.Unlock()

	cacheHit, ok := n.networkIds.ids[identifier]
	if ok {
		return cacheHit, nil
	}

	dbId := network.GetId()
	n.instanceIds.ids[identifier] = dbId
	return dbId, nil
}

func (n *identifierCache) RemoveNetworkId(name string) {
	n.networkIds.mu.Lock()
	defer n.networkIds.mu.Unlock()

	delete(n.networkIds.ids, name)
}
