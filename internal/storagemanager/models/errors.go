package models

import "errors"

var (
	ErrVolumeServiceUnavailable = errors.New("volume service unavailable")
	ErrVolumeNotFound           = errors.New("volume not found")
)
