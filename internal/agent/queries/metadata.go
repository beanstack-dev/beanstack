package queries

import (
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/services"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type GetMetadataQuery struct {
	InterfaceIndex uint32
	SerialNumber   string
}

type GetMetadataResult struct {
	CloudInit *types.CloudInitData
}

type GetMetadataHandler struct {
	dbFactory db.Factory
}

func NewGetMetadataHandler(dbFactory db.Factory) *GetMetadataHandler {
	return &GetMetadataHandler{
		dbFactory: dbFactory,
	}
}

func (h *GetMetadataHandler) Handle(ctx context.Context, query GetMetadataQuery) (GetMetadataResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return GetMetadataResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstanceIdentity(ctx, dbContext, query.InterfaceIndex)
	if err != nil {
		return GetMetadataResult{}, err
	}

	err = instance.VerifySerialNumber(query.SerialNumber)
	if err != nil {
		return GetMetadataResult{}, err
	}

	if instance.CloudInit == nil {
		return GetMetadataResult{}, fmt.Errorf("instance %s has no cloud-init data", instance.ID)
	}

	return GetMetadataResult{CloudInit: instance.CloudInit}, nil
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
