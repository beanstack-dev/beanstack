package queries

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"
)

type ImageHandlers struct {
	dbFactory db.Factory
}

func NewImageHandlers(dbFactory db.Factory) *ImageHandlers {
	return &ImageHandlers{
		dbFactory: dbFactory,
	}
}

type ListImagesQuery struct{}

type ListImagesResult struct {
	Images []*models.Image
}

func (h *ImageHandlers) HandleListImages(ctx context.Context, _ ListImagesQuery) (ListImagesResult, error) {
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
