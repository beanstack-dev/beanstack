//go:build integration

package integrationtest

import (
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/setup"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"github.com/The127/ioc"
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
	provider   *ioc.DependencyProvider
}

func NewEnvironment(database *Database, directory string) (*Environment, error) {
	fake := &Reconciler{}
	dc := ioc.NewDependencyCollection()

	_, err := setup.Database(dc, config.DbConfig{
		Mode:   config.DbModeRqlite,
		Rqlite: config.RqliteConfig{Address: database.Address()},
	})
	if err != nil {
		return nil, fmt.Errorf("setting up the database: %w", err)
	}

	setup.Services(dc, directory, directory, "")
	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) reconciler.Reconciler {
		return fake
	})

	return &Environment{
		Reconciler: fake,
		provider:   dc.BuildProvider(),
	}, nil
}

func (e *Environment) Context(ctx context.Context) context.Context {
	return interceptors.WithScope(ctx, e.provider.NewScope())
}

func (e *Environment) Close() error {
	return e.provider.Close()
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
	dbContext, err := ioc.GetDependency[db.Factory](e.provider).NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	return dbContext, nil
}
