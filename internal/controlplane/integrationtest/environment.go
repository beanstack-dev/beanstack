//go:build integration

package integrationtest

import (
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/controlplane/setup"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type Reconciler struct {
	reconciler.Reconciler

	createdInstances   []uuid.UUID
	reconciledNetworks []uuid.UUID
	reconciledPools    []uuid.UUID
	reconciledVolumes  []uuid.UUID
	convergedVips      []uuid.UUID
}

func (r *Reconciler) CreateInstance(_ context.Context, id uuid.UUID) {
	r.createdInstances = append(r.createdInstances, id)
}

func (r *Reconciler) ReconcileNetwork(_ context.Context, id uuid.UUID) {
	r.reconciledNetworks = append(r.reconciledNetworks, id)
}

func (r *Reconciler) ReconcilePool(_ context.Context, id uuid.UUID) {
	r.reconciledPools = append(r.reconciledPools, id)
}

func (r *Reconciler) ReconcileVolume(_ context.Context, id uuid.UUID) {
	r.reconciledVolumes = append(r.reconciledVolumes, id)
}

func (r *Reconciler) ConvergeVip(_ context.Context, id uuid.UUID) error {
	r.convergedVips = append(r.convergedVips, id)

	return nil
}

func (r *Reconciler) CreatedInstances() []uuid.UUID {
	return r.createdInstances
}

func (r *Reconciler) ReconciledNetworks() []uuid.UUID {
	return r.reconciledNetworks
}

func (r *Reconciler) ReconciledPools() []uuid.UUID {
	return r.reconciledPools
}

func (r *Reconciler) ReconciledVolumes() []uuid.UUID {
	return r.reconciledVolumes
}

func (r *Reconciler) ConvergedVips() []uuid.UUID {
	return r.convergedVips
}

type Environment struct {
	Reconciler        *Reconciler
	DBFactory         db.Factory
	IdentifierLookup  services.IdentifierLookup
	TLSConfigProvider *TLSProvider
}

func NewEnvironment(database *Database) (*Environment, error) {
	dbConnection, err := setup.Database(config.DbConfig{
		Mode:   config.DbModeRqlite,
		Rqlite: config.RqliteConfig{Address: database.Address()},
	})
	if err != nil {
		return nil, fmt.Errorf("setting up the database: %w", err)
	}

	dbFactory := db.NewFactory(dbConnection)

	identifierLookup, err := setup.IdentifierLookup(context.Background(), dbFactory)
	if err != nil {
		return nil, fmt.Errorf("setting up the identifier lookup: %w", err)
	}

	return &Environment{
		Reconciler:        &Reconciler{},
		DBFactory:         dbFactory,
		IdentifierLookup:  identifierLookup,
		TLSConfigProvider: newTLSProvider(),
	}, nil
}

func (e *Environment) StartAgent() *Agent {
	instance := newAgent()

	e.TLSConfigProvider.trust(instance.server.Certificate())

	return instance
}

func (e *Environment) Save(ctx context.Context, insert func(dbContext db.Context)) error {
	dbContext, err := e.newDBContext(ctx)
	if err != nil {
		return err
	}

	insert(dbContext)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving: %w", err)
	}

	return nil
}

func (e *Environment) Node(ctx context.Context, id uuid.UUID) (*models.Node, error) {
	dbContext, err := e.newDBContext(ctx)
	if err != nil {
		return nil, err
	}

	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithID(id))
	if err != nil {
		return nil, fmt.Errorf("finding node: %w", err)
	}

	return node, nil
}

func (e *Environment) newDBContext(ctx context.Context) (db.Context, error) {
	dbContext, err := e.DBFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	return dbContext, nil
}
