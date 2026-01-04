package lock

import (
	"errors"
	"sync"

	"github.com/google/uuid"
)

var LockedError = errors.New("key already locked")

type Manager struct {
	mu sync.Mutex
	m  map[uuid.UUID]struct{}
}

func NewManager() *Manager {
	return &Manager{
		m: make(map[uuid.UUID]struct{}),
	}
}

func (m *Manager) TryLock(id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	_, ok := m.m[id]
	if ok {
		return LockedError
	}

	m.m[id] = struct{}{}
	return nil
}

func (m *Manager) Unlock(id uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.m, id)
}
