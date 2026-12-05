package caching

import "sync"

type Cache[TKey comparable, TValue any] interface {
	Get(key TKey, getter func() (TValue, error)) (TValue, error)
}

type memoryCache[TKey comparable, TValue any] struct {
	mu     sync.RWMutex
	values map[TKey]TValue
}

func NewMemoryCache[TKey comparable, TValue any]() Cache[TKey, TValue] {
	return &memoryCache[TKey, TValue]{
		values: make(map[TKey]TValue),
	}
}

func (k *memoryCache[TKey, TValue]) Get(key TKey, getter func() (TValue, error)) (TValue, error) {
	k.mu.RLock()

	value, ok := k.values[key]
	if ok {
		k.mu.RUnlock()
		return value, nil
	}

	k.mu.RUnlock()
	k.mu.Lock()
	defer k.mu.Unlock()

	value, ok = k.values[key]
	if ok {
		return value, nil
	}

	value, err := getter()
	if err != nil {
		return value, err
	}

	k.values[key] = value

	return value, nil
}
