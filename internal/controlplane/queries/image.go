package queries

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"
)

type ListImagesQuery struct{}

type ListImagesResult struct {
	Images []*models.Image
}

type ListImagesHandler struct {
	dbFactory db.Factory
}

func NewListImagesHandler(dbFactory db.Factory) *ListImagesHandler {
	return &ListImagesHandler{
		dbFactory: dbFactory,
	}
}

func (h *ListImagesHandler) Handle(ctx context.Context, _ ListImagesQuery) (ListImagesResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return ListImagesResult{}, fmt.Errorf("creating db context: %w", err)
	}

	images, err := dbContext.Images().List(ctx, repositories.NewImageFilter())
	if err != nil {
		return ListImagesResult{}, err
	}

	return ListImagesResult{Images: images}, nil
}
