package repositories

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type ImageFilter struct {
	id         *uuid.UUID
	identifier *string
	sha256     *string
	typ        *models.ImageType
}

func NewImageFilter() *ImageFilter {
	return &ImageFilter{}
}

func (f *ImageFilter) Clone() *ImageFilter {
	clone := *f
	return &clone
}

func (f *ImageFilter) WithID(id uuid.UUID) *ImageFilter {
	result := f.Clone()
	result.id = &id

	return result
}

func (f *ImageFilter) HasID() bool {
	return f.id != nil
}

func (f *ImageFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *ImageFilter) WithIdentifier(identifier string) *ImageFilter {
	result := f.Clone()
	result.identifier = &identifier

	return result
}

func (f *ImageFilter) HasIdentifier() bool {
	return f.identifier != nil
}

func (f *ImageFilter) GetIdentifier() string {
	return pointer.DerefOrZero(f.identifier)
}

func (f *ImageFilter) WithSha256(sha256 string) *ImageFilter {
	result := f.Clone()
	result.sha256 = &sha256

	return result
}

func (f *ImageFilter) HasSha256() bool {
	return f.sha256 != nil
}

func (f *ImageFilter) WithType(typ models.ImageType) *ImageFilter {
	result := f.Clone()
	result.typ = &typ

	return result
}

func (f *ImageFilter) HasType() bool {
	return f.typ != nil
}

func (f *ImageFilter) GetType() models.ImageType {
	return pointer.DerefOrZero(f.typ)
}

func (f *ImageFilter) GetSha256() string {
	return pointer.DerefOrZero(f.sha256)
}

type ImageRepository interface {
	Any(ctx context.Context, filter *ImageFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *ImageFilter) (*models.Image, error)
	First(ctx context.Context, filter *ImageFilter) (*models.Image, error)
	List(ctx context.Context, filter *ImageFilter) ([]*models.Image, error)
	Insert(image *models.Image)
	Update(image *models.Image)
	Delete(image *models.Image)
}
