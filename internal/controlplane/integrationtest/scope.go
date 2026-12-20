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
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"errors"
	"fmt"
	"sync"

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

type agentConnector struct {
	mutex  sync.Mutex
	agents map[uuid.UUID]*Agent
}

func (c *agentConnector) Connect(node *models.Node) (*network.ConnectConn, error) {
	c.mutex.Lock()
	agent, found := c.agents[node.GetID()]
	c.mutex.Unlock()

	if !found {
		return nil, fmt.Errorf("no agent started for node %s", node.GetID())
	}

	return agent.connect()
}

type Environment struct {
	Reconciler *Reconciler
	connector  *agentConnector
	provider   *ioc.DependencyProvider
}

func NewEnvironment(database *Database, directory string) (*Environment, error) {
	fake := &Reconciler{}
	connector := &agentConnector{agents: map[uuid.UUID]*Agent{}}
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

	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) services.AgentConnector {
		return connector
	})

	return &Environment{
		Reconciler: fake,
		connector:  connector,
		provider:   dc.BuildProvider(),
	}, nil
}

func (e *Environment) Context(ctx context.Context) context.Context {
	return interceptors.WithScope(ctx, e.provider.NewScope())
}

func (e *Environment) StartAgent(nodeID uuid.UUID) (*Agent, error) {
	agent, err := startAgent()
	if err != nil {
		return nil, fmt.Errorf("starting agent: %w", err)
	}

	e.connector.mutex.Lock()
	e.connector.agents[nodeID] = agent
	e.connector.mutex.Unlock()

	return agent, nil
}

func (e *Environment) Close() error {
	var errs []error

	e.connector.mutex.Lock()

	for _, agent := range e.connector.agents {
		errs = append(errs, agent.close())
	}

	e.connector.mutex.Unlock()

	errs = append(errs, e.provider.Close())

	return errors.Join(errs...)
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
