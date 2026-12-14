package models

import (
	"beanstack/internal/utils/change"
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

var ErrImageNotFound = errors.New("image not found")

var ErrImageNameTaken = errors.New("an image of this type with this name already exists")

var (
	ErrImageSourceInvalid     = errors.New("the image source is not a valid oci reference")
	ErrImageSourceUnavailable = errors.New("the image source could not be downloaded")
	ErrImageSizeMismatch      = errors.New("the image's size does not match the declared size")
	ErrImageHashMismatch      = errors.New("the image's sha256 does not match the declared sha256")
	ErrImageTypeNotFromOci    = errors.New("only container images and microvm root filesystems can be imported from an oci registry")
)
