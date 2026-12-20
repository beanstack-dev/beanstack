package models

import "errors"

var ErrManagerUnavailable = errors.New("a service on this node is unavailable")
