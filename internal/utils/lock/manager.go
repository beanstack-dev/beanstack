package lock

import (
	"errors"
	"sync"

	"github.com/google/uuid"
)

var LockedError = errors.New("key already locked")

type Manager struct {
	mu   sync.Mutex
	cond *sync.Cond
	m    map[uuid.UUID]struct{}
}

func NewManager() *Manager {
	manager := &Manager{
		m: make(map[uuid.UUID]struct{}),
	}
	manager.cond = sync.NewCond(&manager.mu)

	return manager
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

func (m *Manager) Lock(id uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for {
		_, ok := m.m[id]
		if !ok {
			break
		}

		m.cond.Wait()
	}

	m.m[id] = struct{}{}
}

func (m *Manager) Unlock(id uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.m, id)
	m.cond.Broadcast()
}
