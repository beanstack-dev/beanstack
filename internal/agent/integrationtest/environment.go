//go:build integration

package integrationtest

import (
	"beanstack/api/types"
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/services"
	"beanstack/internal/agent/setup"
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/go-clock"
	"github.com/google/uuid"
)

type InstanceCreation struct {
	ID               uuid.UUID
	StartImmediately bool
}

type Reconciler struct {
	reconciler.Reconciler

	mutex                 sync.Mutex
	createdVMs            []InstanceCreation
	modifiedVMs           []uuid.UUID
	createdContainers     []InstanceCreation
	createdMicroVMs       []InstanceCreation
	modifiedMicroVMs      []uuid.UUID
	removedUnusedNetworks [][]uuid.UUID
	ensuredAdapters       []uuid.UUID
	ensureAdapterFailure  error
}

func (r *Reconciler) CreateVM(_ context.Context, id uuid.UUID, startImmediately bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	r.createdVMs = append(r.createdVMs, InstanceCreation{ID: id, StartImmediately: startImmediately})
}

func (r *Reconciler) ModifyVM(_ context.Context, id uuid.UUID) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	r.modifiedVMs = append(r.modifiedVMs, id)
}

func (r *Reconciler) CreateContainer(_ context.Context, id uuid.UUID, startImmediately bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	r.createdContainers = append(r.createdContainers, InstanceCreation{ID: id, StartImmediately: startImmediately})
}

func (r *Reconciler) CreateMicroVM(_ context.Context, id uuid.UUID, startImmediately bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	r.createdMicroVMs = append(r.createdMicroVMs, InstanceCreation{ID: id, StartImmediately: startImmediately})
}

func (r *Reconciler) ModifyMicroVM(_ context.Context, id uuid.UUID) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	r.modifiedMicroVMs = append(r.modifiedMicroVMs, id)
}

func (r *Reconciler) RemoveUnusedNetworks(_ context.Context, networkIDs []uuid.UUID) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	r.removedUnusedNetworks = append(r.removedUnusedNetworks, networkIDs)
}

func (r *Reconciler) EnsureAdapter(_ context.Context, adapterID uuid.UUID) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	r.ensuredAdapters = append(r.ensuredAdapters, adapterID)

	return r.ensureAdapterFailure
}

func (r *Reconciler) FailEnsuringAdaptersWith(err error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	r.ensureAdapterFailure = err
}

func (r *Reconciler) CreatedVMs() []InstanceCreation {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	return append([]InstanceCreation(nil), r.createdVMs...)
}

func (r *Reconciler) ModifiedVMs() []uuid.UUID {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	return append([]uuid.UUID(nil), r.modifiedVMs...)
}

func (r *Reconciler) CreatedContainers() []InstanceCreation {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	return append([]InstanceCreation(nil), r.createdContainers...)
}

func (r *Reconciler) CreatedMicroVMs() []InstanceCreation {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	return append([]InstanceCreation(nil), r.createdMicroVMs...)
}

func (r *Reconciler) ModifiedMicroVMs() []uuid.UUID {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	return append([]uuid.UUID(nil), r.modifiedMicroVMs...)
}

func (r *Reconciler) RemovedUnusedNetworks() [][]uuid.UUID {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	return append([][]uuid.UUID(nil), r.removedUnusedNetworks...)
}

func (r *Reconciler) EnsuredAdapters() []uuid.UUID {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	return append([]uuid.UUID(nil), r.ensuredAdapters...)
}

type Environment struct {
	Reconciler      *Reconciler
	DBFactory       db.Factory
	EventFanout     fanout.Fanout[*types.Event]
	Clock           clock.Service
	SetTime         clock.TimeSetterFn
	TerminalService services.TerminalService
	Managers        *Managers
}

var startOfTime = time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

func NewEnvironment(directory string) (*Environment, error) {
	dbConnection, err := setup.Database(config.DbConfig{
		Mode:   config.DbModeSqlite,
		Sqlite: config.SqliteConfig{File: filepath.Join(directory, "agent.db")},
	})
	if err != nil {
		return nil, fmt.Errorf("setting up the database: %w", err)
	}

	err = dbConnection.Migrate(context.Background())
	if err != nil {
		return nil, fmt.Errorf("migrating the database: %w", err)
	}

	clk, setTime := clock.NewMockClock(startOfTime)

	terminalService := services.NewTerminalService()

	managers, err := StartManagers(terminalService)
	if err != nil {
		return nil, fmt.Errorf("starting the managers: %w", err)
	}

	return &Environment{
		Reconciler:      &Reconciler{},
		DBFactory:       db.NewDbFactory(dbConnection),
		EventFanout:     fanout.NewWithGuaranteedDelivery[*types.Event](),
		Clock:           clk,
		SetTime:         setTime,
		TerminalService: terminalService,
		Managers:        managers,
	}, nil
}

func (e *Environment) Endpoints() services.Endpoints {
	return e.Managers.Endpoints()
}

func (e *Environment) Stop() error {
	err := e.Managers.Stop()

	e.EventFanout.Stop()

	return err
}

func (e *Environment) Save(ctx context.Context, change func(dbContext db.Context)) error {
	dbContext, err := e.DBFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	change(dbContext)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving: %w", err)
	}

	return nil
}
