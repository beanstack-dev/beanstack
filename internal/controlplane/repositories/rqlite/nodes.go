package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils"
	"beanstack/internal/utils/change"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/huandu/go-sqlbuilder"
	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

type node struct {
	base

	machineId              string
	certificateFingerprint string
	address                string
	mgmtPort               int
	healthPort             int

	nodePool string
	arch     string

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	cpuCountReserved  uint32
	ramBytesReserved  uint64
	diskBytesReserved uint64
}

func scanNode(values []any) (*node, error) {
	idx := utils.NewCounter()

	id := values[idx.Next()].(string)

	version, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	machineId := values[idx.Next()].(string)
	certificateFingerprint := values[idx.Next()].(string)
	address := values[idx.Next()].(string)

	mgmtPort, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing mgmt port: %w", err)
	}

	healthPort, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing health port: %w", err)
	}

	nodePool := values[idx.Next()].(string)
	arch := values[idx.Next()].(string)

	cpuCount, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing cpu count: %w", err)
	}

	ramBytes, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing ram bytes: %w", err)
	}

	diskBytes, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing disk bytes: %w", err)
	}

	cpuCountReserved, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing cpu count reserved: %w", err)
	}

	ramBytesReserved, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing ram bytes reserved: %w", err)
	}

	diskBytesReserved, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing disk bytes reserved: %w", err)
	}

	return &node{
		base: base{
			id:      id,
			version: int(version),
		},

		machineId:              machineId,
		certificateFingerprint: certificateFingerprint,
		address:                address,
		mgmtPort:               int(mgmtPort),
		healthPort:             int(healthPort),

		nodePool: nodePool,
		arch:     arch,

		cpuCount:  uint32(cpuCount),
		ramBytes:  uint64(ramBytes),
		diskBytes: uint64(diskBytes),

		cpuCountReserved:  uint32(cpuCountReserved),
		ramBytesReserved:  uint64(ramBytesReserved),
		diskBytesReserved: uint64(diskBytesReserved),
	}, nil
}

func mapNode(n *repositories.Node) *node {
	return &node{
		base: mapBase(n.Base),

		machineId:              n.GetMachineId(),
		certificateFingerprint: hex.EncodeToString(n.GetCertificateFingerprint()),
		address:                n.GetAddress(),
		mgmtPort:               n.GetMgmtPort(),
		healthPort:             n.GetHealthPort(),

		nodePool: n.GetNodePool(),
		arch:     n.GetArch(),

		cpuCount:  n.GetCpuCount(),
		ramBytes:  n.GetRamBytes(),
		diskBytes: n.GetDiskBytes(),

		cpuCountReserved:  n.GetCpuCountReserved(),
		ramBytesReserved:  n.GetRamBytesReserved(),
		diskBytesReserved: n.GetDiskBytesReserved(),
	}
}

func (n *node) Map() (*repositories.Node, error) {
	var certificateFingerprint []byte
	if n.certificateFingerprint != "" {
		var err error
		certificateFingerprint, err = hex.DecodeString(n.certificateFingerprint)
		if err != nil {
			return nil, fmt.Errorf("decoding certificate fingerprint from db: %w", err)
		}
	}

	return repositories.NewNodeFromDb(
		n.machineId,
		certificateFingerprint,
		n.address,
		n.mgmtPort,
		n.healthPort,

		n.nodePool,
		n.arch,

		n.cpuCount,
		n.ramBytes,
		n.diskBytes,

		n.cpuCountReserved,
		n.ramBytesReserved,
		n.diskBytesReserved,

		n.MapBase(),
	), nil
}

type NodeRepository struct {
	client        *rqlitehttp.Client
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteNodeRepository(client *rqlitehttp.Client, tracker *change.Tracker, itemType int) *NodeRepository {
	return &NodeRepository{
		client:        client,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *NodeRepository) selectQuery(filter *repositories.NodeFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"machine_id",
		"certificate_fingerprint",
		"address",
		"mgmt_port",
		"health_port",
		"node_pool",
		"arch",
		"cpu_count",
		"ram_bytes",
		"disk_bytes",
		"cpu_count_reserved",
		"ram_bytes_reserved",
		"disk_bytes_reserved",
	).From("nodes")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	if filter.HasMachineId() {
		s.Where(s.Equal("machine_id", filter.GetMachineId()))
	}

	if filter.HasNodePool() {
		s.Where(s.Equal("node_pool", filter.GetNodePool()))
	}

	if filter.HasArch() {
		s.Where(s.Equal("arch", filter.GetArch()))
	}

	return s
}

func (r *NodeRepository) Any(ctx context.Context, filter *repositories.NodeFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrNodeNotFound) {
		return false, nil
	}

	return true, err
}

func (r *NodeRepository) FirstOrNil(ctx context.Context, filter *repositories.NodeFilter) (*repositories.Node, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrNodeNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *NodeRepository) First(ctx context.Context, filter *repositories.NodeFilter) (*repositories.Node, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	response, err := r.client.QuerySingle(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying rqlite: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return nil, fmt.Errorf("querying rqlite: %s", message)
	}

	results := response.GetQueryResults()
	if len(results) == 0 {
		return nil, repositories.ErrNodeNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, repositories.ErrNodeNotFound
	}

	n, err := scanNode(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning node: %w", err)
	}

	return n.Map()
}

func (r *NodeRepository) FindNodeForScheduling(ctx context.Context, filter repositories.SchedulingFilter) (*repositories.Node, error) {
	nodeFilter := repositories.NewNodeFilter().
		WithArch(filter.Arch)

	if filter.NodePool != "" {
		nodeFilter = nodeFilter.WithNodePool(filter.NodePool)
	}

	s := r.selectQuery(nodeFilter)

	if filter.SchedulingGroup != "" {
		v := s.Var(filter.SchedulingGroup)
		s.SelectMore(fmt.Sprintf(
			"(select count(*) from instances where node_id = nodes.id and scheduling_group = %s) as instances_count",
			v,
		))
	}

	s.Where(s.GreaterEqualThan("(cpu_count - cpu_count_reserved)", filter.CpuCount))
	s.Where(s.GreaterEqualThan("(ram_bytes - ram_bytes_reserved)", filter.RamBytes))
	s.Where(s.GreaterEqualThan("(disk_bytes - disk_bytes_reserved)", filter.DiskBytes))

	if filter.SchedulingGroup != "" {
		s.OrderByDesc("instances_count")
	}

	s.OrderByAsc("ram_bytes - ram_bytes_reserved")

	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	response, err := r.client.QuerySingle(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying rqlite: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return nil, fmt.Errorf("querying rqlite: %s", message)
	}

	results := response.GetQueryResults()
	if len(results) == 0 {
		return nil, repositories.ErrNodeNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, repositories.ErrNodeNotFound
	}

	n, err := scanNode(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning node: %w", err)
	}

	return n.Map()
}

func (r *NodeRepository) List(ctx context.Context, filter *repositories.NodeFilter) ([]*repositories.Node, error) {
	s := r.selectQuery(filter)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	response, err := r.client.QuerySingle(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying rqlite: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return nil, fmt.Errorf("querying rqlite: %s", message)
	}

	results := response.GetQueryResults()
	if len(results) == 0 {
		return nil, nil
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, nil
	}

	nodes := make([]*repositories.Node, 0, len(result.Values))
	for _, values := range result.Values {
		n, err := scanNode(values)
		if err != nil {
			return nil, fmt.Errorf("scanning node: %w", err)
		}

		node, err := n.Map()
		if err != nil {
			return nil, err
		}

		nodes = append(nodes, node)
	}

	return nodes, nil
}

func (r *NodeRepository) ListNodePools(ctx context.Context) ([]string, error) {
	s := sqlbuilder.Select("node_pool").Distinct().From("nodes")

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	response, err := r.client.QuerySingle(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying rqlite: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return nil, fmt.Errorf("querying rqlite: %s", message)
	}

	results := response.GetQueryResults()
	if len(results) == 0 {
		return nil, nil
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, nil
	}

	nodePools := make([]string, 0, len(result.Values))
	for _, values := range result.Values {
		nodePools = append(nodePools, values[0].(string))
	}

	return nodePools, nil

}

func (r *NodeRepository) Insert(node *repositories.Node) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, node))
}

func (r *NodeRepository) CreateInsertStatement(node *repositories.Node) *rqlitehttp.SQLStatement {
	mapped := mapNode(node)

	s := sqlbuilder.InsertInto("nodes")
	s.Cols(
		"id",
		"version",
		"machine_id",
		"certificate_fingerprint",
		"address",
		"mgmt_port",
		"health_port",
		"node_pool",
		"arch",
		"cpu_count",
		"ram_bytes",
		"disk_bytes",
	)
	s.Values(
		mapped.id,
		1,
		mapped.machineId,
		mapped.certificateFingerprint,
		mapped.address,
		mapped.mgmtPort,
		mapped.healthPort,
		mapped.nodePool,
		mapped.arch,
		mapped.cpuCount,
		mapped.ramBytes,
		mapped.diskBytes,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	node.SetVersion(1)
	node.ClearChanges()
	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *NodeRepository) Update(node *repositories.Node) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, node))
}

func (r *NodeRepository) CreateUpdateStatement(n *repositories.Node) (*rqlitehttp.SQLStatement, error) {
	if !n.HasChanges() {
		return nil, nil
	}

	mapped := mapNode(n)

	s := sqlbuilder.Update("nodes")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range n.GetChanges() {
		switch field {
		case repositories.NodeNodePoolChange:
			s.SetMore(s.Assign("node_pool", mapped.nodePool))

		case repositories.NodeRamBytesChange:
			s.SetMore(s.Assign("ram_bytes", mapped.ramBytes))

		case repositories.NodeDiskBytesChange:
			s.SetMore(s.Assign("disk_bytes", mapped.diskBytes))

		case repositories.NodeCpuCountChange:
			s.SetMore(s.Assign("cpu_count", mapped.cpuCount))

		case repositories.NodeCpuCountReservedChange:
			s.SetMore(s.Assign("cpu_count_reserved", mapped.cpuCountReserved))

		case repositories.NodeRamBytesReservedChange:
			s.SetMore(s.Assign("ram_bytes_reserved", mapped.ramBytesReserved))

		case repositories.NodeDiskBytesReservedChange:
			s.SetMore(s.Assign("disk_bytes_reserved", mapped.diskBytesReserved))

		default:
			return nil, fmt.Errorf("unknown change type: %v", field)
		}
	}

	s.SetMore(s.Assign("version", mapped.version+1))
	s.Where(s.Equal("version", mapped.version))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	n.SetVersion(mapped.version + 1)
	n.ClearChanges()
	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}
