package queries

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type ListImagesQuery struct{}

type ListImagesResult struct {
	Images []*models.Image
}

func HandleListImages(ctx context.Context, _ ListImagesQuery) (ListImagesResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return ListImagesResult{}, fmt.Errorf("creating db context: %w", err)
	}

	images, err := dbContext.Images().List(ctx, repositories.NewImageFilter())
	if err != nil {
		return ListImagesResult{}, err
	}

	return ListImagesResult{Images: images}, nil
}
