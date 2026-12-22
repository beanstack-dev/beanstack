package models

import "errors"

var (
	ErrVolumeNotFound = errors.New("volume not found")
	ErrVolumeTaken    = errors.New("volume already exists with another size or content")
)
