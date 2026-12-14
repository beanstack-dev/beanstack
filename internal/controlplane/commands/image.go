package commands

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"os"

	"github.com/The127/ioc"
)

type DeleteImageCommand struct {
	Identifier string
}

type DeleteImageResult struct{}

func HandleDeleteImage(ctx context.Context, command DeleteImageCommand) (DeleteImageResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return DeleteImageResult{}, fmt.Errorf("creating db context: %w", err)
	}

	image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithIdentifier(command.Identifier))
	if err != nil {
		return DeleteImageResult{}, err
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("image_sha256", image.GetSha256()))

	dbContext.Images().Delete(image)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DeleteImageResult{}, err
	}

	stillReferenced, err := dbContext.Images().Any(ctx, repositories.NewImageFilter().WithSha256(image.GetSha256()).WithType(image.GetType()))
	if err != nil {
		return DeleteImageResult{}, fmt.Errorf("checking for other images sharing this file: %w", err)
	}

	if stillReferenced {
		return DeleteImageResult{}, nil
	}

	imageStorage := ioc.GetDependency[services.ImageStorage](scope)

	err = os.Remove(imageStorage.Path(image.GetSha256(), image.GetType()))
	if err != nil && !os.IsNotExist(err) {
		return DeleteImageResult{}, err
	}

	return DeleteImageResult{}, nil
}
