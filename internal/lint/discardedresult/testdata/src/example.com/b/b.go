package b

import "errors"

type Filter struct {
	name string
}

func (f *Filter) WithName(name string) *Filter {
	return &Filter{name: name}
}

func Value() int {
	return 1
}

func ValueAndError() (int, error) {
	return 1, nil
}

func OnlyError() error {
	return errors.New("b")
}

func Nothing() {}

func Generic[T any](value T) T {
	return value
}

type Getter interface {
	Get() string
}
