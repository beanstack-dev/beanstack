package repositories

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type ImageType string

const (
	ImageTypeVMImage        ImageType = "vm-image"
	ImageTypeMicroVMRootFs  ImageType = "microvm-rootfs"
	ImageTypeMicroVMKernel  ImageType = "microvm-kernel"
	ImageTypeContainerImage ImageType = "container-image"
)

type InitMode string

const (
	InitModeImage     InitMode = "image"
	InitModeBeanstack InitMode = "beanstack"
)

type ImageChange int

const (
	ImageNameChange        ImageChange = iota
	ImageDescriptionChange ImageChange = iota
)

type Image struct {
	Base
	change.List[ImageChange]

	sha256 string

	typ  ImageType
	arch string

	name        *string
	description *string

	metadata *string

	initMode InitMode

	size uint64
}

func NewImage(
	id uuid.UUID,
	sha256 string,
	typ ImageType,
	arch string,
	name *string,
	description *string,
	metadata *string,
	initMode InitMode,
	size uint64,
) *Image {
	return &Image{
		Base:        NewBaseWithID(id),
		List:        change.NewChanges[ImageChange](),
		sha256:      sha256,
		typ:         typ,
		arch:        arch,
		name:        name,
		description: description,
		metadata:    metadata,
		initMode:    initMode,
		size:        size,
	}
}

func NewImageFromDb(
	sha256 string,
	typ ImageType,
	arch string,
	name *string,
	description *string,
	metadata *string,
	initMode InitMode,
	size uint64,
	base Base,
) *Image {
	return &Image{
		Base:        base,
		List:        change.NewChanges[ImageChange](),
		sha256:      sha256,
		typ:         typ,
		arch:        arch,
		name:        name,
		description: description,
		metadata:    metadata,
		initMode:    initMode,
		size:        size,
	}
}

func (i *Image) GetArch() string {
	return i.arch
}

func (i *Image) GetName() *string {
	return i.name
}

func (i *Image) SetName(name *string) {
	if name == i.name {
		return
	}

	i.name = name
	i.TrackChange(ImageNameChange)
}

func (i *Image) GetDescription() *string {
	return i.description
}

func (i *Image) GetMetadata() *string {
	return i.metadata
}

func (i *Image) GetInitMode() InitMode {
	return i.initMode
}

func (i *Image) SetDescription(description *string) {
	if description == i.description {
		return
	}

	i.description = description
	i.TrackChange(ImageDescriptionChange)
}

func (i *Image) GetSha256() string {
	return i.sha256
}

func (i *Image) GetType() ImageType {
	return i.typ
}

func (i *Image) GetSize() uint64 {
	return i.size
}

type ImageFilter struct {
	id         *uuid.UUID
	identifier *string
	sha256     *string
	typ        *ImageType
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

func (f *ImageFilter) WithType(typ ImageType) *ImageFilter {
	result := f.Clone()
	result.typ = &typ

	return result
}

func (f *ImageFilter) HasType() bool {
	return f.typ != nil
}

func (f *ImageFilter) GetType() ImageType {
	return pointer.DerefOrZero(f.typ)
}

func (f *ImageFilter) GetSha256() string {
	return pointer.DerefOrZero(f.sha256)
}

var ErrImageNotFound = errors.New("image not found")

var ErrImageNameTaken = errors.New("an image of this type with this name already exists")

type ImageRepository interface {
	Any(ctx context.Context, filter *ImageFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *ImageFilter) (*Image, error)
	First(ctx context.Context, filter *ImageFilter) (*Image, error)
	List(ctx context.Context, filter *ImageFilter) ([]*Image, error)
	Insert(image *Image)
	Update(image *Image)
	Delete(image *Image)
}
