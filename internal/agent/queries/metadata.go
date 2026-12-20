package queries

import (
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/services"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type GetInstanceMetadataQuery struct {
	InterfaceIndex uint32
	SerialNumber   string
}

type GetInstanceMetadataResult struct {
	CloudInit *types.CloudInitData
}

type GetInstanceMetadataHandler struct {
	dbFactory db.Factory
}

func NewGetInstanceMetadataHandler(dbFactory db.Factory) *GetInstanceMetadataHandler {
	return &GetInstanceMetadataHandler{
		dbFactory: dbFactory,
	}
}

func (h *GetInstanceMetadataHandler) Handle(ctx context.Context, query GetInstanceMetadataQuery) (GetInstanceMetadataResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return GetInstanceMetadataResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstanceIdentity(ctx, dbContext, query.InterfaceIndex)
	if err != nil {
		return GetInstanceMetadataResult{}, err
	}

	err = instance.VerifySerialNumber(query.SerialNumber)
	if err != nil {
		return GetInstanceMetadataResult{}, err
	}

	if instance.CloudInit == nil {
		return GetInstanceMetadataResult{}, fmt.Errorf("instance %s has no cloud-init data", instance.ID)
	}

	return GetInstanceMetadataResult{CloudInit: instance.CloudInit}, nil
}

type ResolveInstanceQuery struct {
	InterfaceIndex uint32
	SerialNumber   string
}

type ResolveInstanceResult struct {
	InstanceID uuid.UUID
}

type ResolveInstanceHandler struct {
	dbFactory db.Factory
}

func NewResolveInstanceHandler(dbFactory db.Factory) *ResolveInstanceHandler {
	return &ResolveInstanceHandler{
		dbFactory: dbFactory,
	}
}

func (h *ResolveInstanceHandler) Handle(ctx context.Context, query ResolveInstanceQuery) (ResolveInstanceResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return ResolveInstanceResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstanceIdentity(ctx, dbContext, query.InterfaceIndex)
	if err != nil {
		return ResolveInstanceResult{}, err
	}

	err = instance.VerifySerialNumber(query.SerialNumber)
	if err != nil {
		return ResolveInstanceResult{}, err
	}

	return ResolveInstanceResult{InstanceID: instance.ID}, nil
}
