package rqlite

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/repositories/rqlite"
	"beanstack/internal/utils/change"
	"context"
	"fmt"

	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

const (
	nodesType = iota
	instancesType
	volumesType
	networksType
	vnisType
	networkAdaptersType
	instanceReconciliationStatesType
	joinedNodesType
	imagesType
	ipAddressesType
	poolsType
)

type Context struct {
	client        *rqlitehttp.Client
	dbFacade      rqlite.DbFacade
	changeTracker *change.Tracker

	nodes                        *rqlite.NodeRepository
	instances                    *rqlite.InstanceRepository
	volumes                      *rqlite.VolumeRepository
	networks                     *rqlite.NetworkRepository
	vnis                         *rqlite.VniRepository
	networkAdapters              *rqlite.NetworkAdapterRepository
	instanceReconciliationStates *rqlite.InstanceReconciliationStateRespository
	joinedNodes                  *rqlite.JoinedNodeRepository
	images                       *rqlite.ImageRepository
	ipAddresses                  *rqlite.IPAddressRepository
	pools                        *rqlite.PoolRepository
}

func newContext(client *rqlitehttp.Client) db.Context {
	return &Context{
		client:        client,
		dbFacade:      NewLoggingFacade(client),
		changeTracker: change.NewTracker(),
	}
}

func (t *Context) Images() repositories.ImageRepository {
	if t.images == nil {
		t.images = rqlite.NewRqliteImageRepository(t.dbFacade, t.changeTracker, imagesType)
	}

	return t.images
}

func (t *Context) Nodes() repositories.NodeRepository {
	if t.nodes == nil {
		t.nodes = rqlite.NewRqliteNodeRepository(t.dbFacade, t.changeTracker, nodesType)
	}

	return t.nodes
}

func (t *Context) Instances() repositories.InstanceRepository {
	if t.instances == nil {
		t.instances = rqlite.NewRqliteInstanceRepository(t.dbFacade, t.changeTracker, instancesType)
	}

	return t.instances
}

func (t *Context) Volumes() repositories.VolumeRepository {
	if t.volumes == nil {
		t.volumes = rqlite.NewRqliteVolumeRepository(t.dbFacade, t.changeTracker, volumesType)
	}

	return t.volumes
}

func (t *Context) Pools() repositories.PoolRepository {
	if t.pools == nil {
		t.pools = rqlite.NewRqlitePoolRepository(t.dbFacade, t.changeTracker, poolsType)
	}

	return t.pools
}

func (t *Context) Networks() repositories.NetworkRepository {
	if t.networks == nil {
		t.networks = rqlite.NewRqliteNetworkRepository(t.dbFacade, t.changeTracker, networksType)
	}

	return t.networks
}

func (t *Context) Vnis() repositories.VniRepository {
	if t.vnis == nil {
		t.vnis = rqlite.NewRqliteVniRepository(t.dbFacade, t.changeTracker, vnisType)
	}

	return t.vnis
}

func (t *Context) NetworkAdapters() repositories.NetworkAdapterRepository {
	if t.networkAdapters == nil {
		t.networkAdapters = rqlite.NewRqliteNetworkAdapterRepository(t.dbFacade, t.changeTracker, networkAdaptersType)
	}

	return t.networkAdapters
}

func (t *Context) IPAddresses() repositories.IPAddressRepository {
	if t.ipAddresses == nil {
		t.ipAddresses = rqlite.NewRqliteIPAddressRepository(t.dbFacade, t.changeTracker, ipAddressesType)
	}

	return t.ipAddresses
}

func (t *Context) InstanceReconciliationStates() repositories.InstanceReconciliationStateRepository {
	if t.instanceReconciliationStates == nil {
		t.instanceReconciliationStates = rqlite.NewRqliteInstanceReconciliationStateRepository(t.dbFacade, t.changeTracker, instanceReconciliationStatesType)
	}

	return t.instanceReconciliationStates
}

func (t *Context) JoinedNodes() repositories.JoinedNodeRepository {
	if t.joinedNodes == nil {
		t.joinedNodes = rqlite.NewRqliteJoinedNodeRepository(t.dbFacade, t.changeTracker, joinedNodesType)
	}

	return t.joinedNodes
}

func (t *Context) SaveChanges(ctx context.Context) error {
	var (
		statements []*rqlitehttp.SQLStatement
		tables     []string
	)

	changes := t.changeTracker.GetChanges()
	if len(changes) == 0 {
		return nil
	}

	for _, c := range changes {
		statement, err := t.createStatement(c)
		if err != nil {
			return fmt.Errorf("failed to create statement: %w", err)
		}

		if statement == nil {
			continue
		}

		table, err := tableOf(c.GetItemType())
		if err != nil {
			return err
		}

		statements = append(statements, statement)
		tables = append(tables, table)
	}

	if len(statements) == 0 {
		return nil
	}

	response, err := t.client.Execute(ctx, statements, &rqlitehttp.ExecuteOptions{
		Transaction: true,
	})
	if err != nil {
		return fmt.Errorf("executing sql: %w", err)
	}

	hasError, errorIndex, message := response.HasError()
	if !hasError {
		return nil
	}

	saveErr := db.SaveChangesError{
		Msg:       message,
		Violation: db.ParseConstraintViolation(message),
	}
	if errorIndex >= 0 {
		saveErr.SQL = statements[errorIndex].SQL
		saveErr.Table = tables[errorIndex]
	}

	domainErr := constraintError(saveErr.Violation, saveErr.Table)
	if domainErr != nil {
		return fmt.Errorf("%w: %w", domainErr, saveErr)
	}

	return saveErr
}

func tableOf(itemType int) (string, error) {
	switch itemType {
	case nodesType:
		return "nodes", nil
	case instancesType:
		return "instances", nil
	case volumesType:
		return "volumes", nil
	case networksType:
		return "networks", nil
	case vnisType:
		return "vnis", nil
	case networkAdaptersType:
		return "network_adapters", nil
	case instanceReconciliationStatesType:
		return "instance_reconciliation_states", nil
	case joinedNodesType:
		return "joined_nodes", nil
	case imagesType:
		return "images", nil
	case ipAddressesType:
		return "ip_addresses", nil
	case poolsType:
		return "pools", nil
	default:
		return "", fmt.Errorf("unknown change type: %d", itemType)
	}
}

func (t *Context) createStatement(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetItemType() {
	case nodesType:
		return t.getNodeChange(c)

	case instancesType:
		return t.getInstanceChange(c)

	case volumesType:
		return t.getVolumeChange(c)

	case networksType:
		return t.getNetworkChange(c)

	case vnisType:
		return t.getVniChange(c)

	case networkAdaptersType:
		return t.getNetworkAdapterChange(c)

	case instanceReconciliationStatesType:
		return t.getInstanceReconciliationStateChange(c)

	case joinedNodesType:
		return t.getJoinedNodeChange(c)

	case imagesType:
		return t.getImageChange(c)

	case ipAddressesType:
		return t.getIPAddressChange(c)

	case poolsType:
		return t.getPoolChange(c)

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetItemType())
	}
}

func (t *Context) getPoolChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case change.Added:
		return t.pools.CreateInsertStatement(c.GetItem().(*models.Pool)), nil

	case change.Updated:
		return t.pools.CreateUpdateStatement(c.GetItem().(*models.Pool))

	case change.Deleted:
		return t.pools.CreateDeleteStatement(c.GetItem().(*models.Pool)), nil

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}

func (t *Context) getNodeChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case change.Added:
		return t.nodes.CreateInsertStatement(c.GetItem().(*models.Node)), nil

	case change.Updated:
		return t.nodes.CreateUpdateStatement(c.GetItem().(*models.Node))

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}

func (t *Context) getInstanceChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case change.Added:
		return t.instances.CreateInsertStatement(c.GetItem().(*models.Instance)), nil

	case change.Updated:
		return t.instances.CreateUpdateStatement(c.GetItem().(*models.Instance))

	case change.Deleted:
		return t.instances.CreateDeleteStatement(c.GetItem().(*models.Instance))

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}

func (t *Context) getVolumeChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case change.Added:
		return t.volumes.CreateInsertStatement(c.GetItem().(*models.Volume)), nil

	case change.Updated:
		return t.volumes.CreateUpdateStatement(c.GetItem().(*models.Volume))

	case change.Deleted:
		return t.volumes.CreateDeleteStatement(c.GetItem().(*models.Volume)), nil

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}

func (t *Context) getNetworkChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case change.Added:
		return t.networks.CreateInsertStatement(c.GetItem().(*models.Network)), nil

	case change.Updated:
		return t.networks.CreateUpdateStatement(c.GetItem().(*models.Network))

	case change.Deleted:
		return t.networks.CreateDeleteStatement(c.GetItem().(*models.Network)), nil

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}

func (t *Context) getVniChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case change.Added:
		return t.vnis.CreateInsertStatement(c.GetItem().(*models.Vni)), nil

	case change.Updated:
		return t.vnis.CreateUpdateStatement(c.GetItem().(*models.Vni))

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}

func (t *Context) getIPAddressChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case change.Added:
		return t.ipAddresses.CreateInsertStatement(c.GetItem().(*models.IPAddress)), nil

	case change.Updated:
		return t.ipAddresses.CreateUpdateStatement(c.GetItem().(*models.IPAddress))

	case change.Deleted:
		return t.ipAddresses.CreateDeleteStatement(c.GetItem().(*models.IPAddress)), nil

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}

func (t *Context) getNetworkAdapterChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case change.Added:
		return t.networkAdapters.CreateInsertStatement(c.GetItem().(*models.NetworkAdapter)), nil

	case change.Updated:
		return t.networkAdapters.CreateUpdateStatement(c.GetItem().(*models.NetworkAdapter))

	case change.Deleted:
		return t.networkAdapters.CreateDeleteStatement(c.GetItem().(*models.NetworkAdapter)), nil

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}

func (t *Context) getInstanceReconciliationStateChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	return t.instanceReconciliationStates.CreateUpsertStatement(c.GetItem().(*models.InstanceReconciliationState)), nil
}

func (t *Context) getJoinedNodeChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case -1:
		return t.joinedNodes.CreateUpsertStatement(c.GetItem().(*models.JoinedNode)), nil

	case change.Deleted:
		return t.joinedNodes.CreateDeleteStatement(c.GetItem().(*models.JoinedNode)), nil

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}

func (t *Context) getImageChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case change.Added:
		return t.images.CreateInsertStatement(c.GetItem().(*models.Image)), nil

	case change.Updated:
		return t.images.CreateUpdateStatement(c.GetItem().(*models.Image))

	case change.Deleted:
		return t.images.CreateDeleteStatement(c.GetItem().(*models.Image))

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}
