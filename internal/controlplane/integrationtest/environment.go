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

	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

type Reconciler struct {
	reconciler.Reconciler

	createdInstances []uuid.UUID
}

func (r *Reconciler) CreateInstance(_ context.Context, id uuid.UUID) {
	r.createdInstances = append(r.createdInstances, id)
}

func (r *Reconciler) ReconcileNetwork(_ context.Context, _ uuid.UUID) {}

func (r *Reconciler) CreatedInstances() []uuid.UUID {
	return r.createdInstances
}

type Environment struct {
	Reconciler *Reconciler
	Mediator   mediatr.Mediator
	dbFactory  db.Factory
}

func NewEnvironment(database *Database, directory string) (*Environment, error) {
	fake := &Reconciler{}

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

	mediator := setup.Mediator(setup.Dependencies{
		DBFactory:        dbFactory,
		Reconciler:       fake,
		IdentifierLookup: identifierLookup,
		ImageStorage:     services.NewImageStorage(directory, directory),
		Southbound:       services.Southbound{},
	})

	return &Environment{
		Reconciler: fake,
		Mediator:   mediator,
		dbFactory:  dbFactory,
	}, nil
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
	dbContext, err := e.dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	return dbContext, nil
}
