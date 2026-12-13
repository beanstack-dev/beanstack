package repositories

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type NodeChange int

const (
	NodeNodePoolChange NodeChange = iota
	NodeCPUCountChange
	NodeRAMBytesChange
	NodeDiskBytesChange
	NodeCPUCountReservedChange
	NodeRAMBytesReservedChange
	NodeDiskBytesReservedChange
)

type Node struct {
	Base
	change.List[NodeChange]

	machineID              string
	certificateFingerprint []byte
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

func NewNode(
	machineID string,
	certificateFingerprint []byte,
	address string,
	mgmtPort int,
	healthPort int,
	nodePool string,
	arch string,
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
) *Node {
	return &Node{
		Base:                   NewBase(),
		List:                   change.NewChanges[NodeChange](),
		machineID:              machineID,
		certificateFingerprint: certificateFingerprint,
		address:                address,
		mgmtPort:               mgmtPort,
		healthPort:             healthPort,
		nodePool:               nodePool,
		arch:                   arch,
		cpuCount:               cpuCount,
		ramBytes:               ramBytes,
		diskBytes:              diskBytes,
	}
}

func NewNodeFromDb(
	machineID string,
	certificateFingerprint []byte,
	address string,
	mgmtPort int,
	healthPort int,
	nodePool string,
	arch string,
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	cpuCountReserved uint32,
	ramBytesReserved uint64,
	diskBytesReserved uint64,
	base Base,
) *Node {
	return &Node{
		Base: base,
		List: change.NewChanges[NodeChange](),

		machineID:              machineID,
		certificateFingerprint: certificateFingerprint,
		address:                address,
		mgmtPort:               mgmtPort,
		healthPort:             healthPort,

		nodePool: nodePool,
		arch:     arch,

		cpuCount:  cpuCount,
		ramBytes:  ramBytes,
		diskBytes: diskBytes,

		cpuCountReserved:  cpuCountReserved,
		ramBytesReserved:  ramBytesReserved,
		diskBytesReserved: diskBytesReserved,
	}
}

func (n *Node) GetMachineID() string {
	return n.machineID
}

func (n *Node) GetCertificateFingerprint() []byte {
	return n.certificateFingerprint
}

func (n *Node) GetAddress() string {
	return n.address
}

func (n *Node) GetMgmtPort() int {
	return n.mgmtPort
}

func (n *Node) GetHealthPort() int {
	return n.healthPort
}

func (n *Node) GetNodePool() string {
	return n.nodePool
}

func (n *Node) SetNodePool(nodePool string) {
	if nodePool == n.nodePool {
		return
	}

	n.nodePool = nodePool
	n.TrackChange(NodeNodePoolChange)
}

func (n *Node) GetArch() string {
	return n.arch
}

func (n *Node) GetCPUCount() uint32 {
	return n.cpuCount
}

func (n *Node) SetCPUCount(cpuCount uint32) {
	if cpuCount == n.cpuCount {
		return
	}

	n.cpuCount = cpuCount
	n.TrackChange(NodeCPUCountChange)
}

func (n *Node) GetRAMBytes() uint64 {
	return n.ramBytes
}

func (n *Node) SetRAMBytes(ramBytes uint64) {
	if ramBytes == n.ramBytes {
		return
	}

	n.ramBytes = ramBytes
	n.TrackChange(NodeRAMBytesChange)
}

func (n *Node) GetDiskBytes() uint64 {
	return n.diskBytes
}

func (n *Node) SetDiskBytes(diskBytes uint64) {
	if diskBytes == n.diskBytes {
		return
	}

	n.diskBytes = diskBytes
	n.TrackChange(NodeDiskBytesChange)
}

func (n *Node) GetCPUCountReserved() uint32 {
	return n.cpuCountReserved
}

func (n *Node) SetCPUCountReserved(cpuCountReserved uint32) {
	if cpuCountReserved == n.cpuCountReserved {
		return
	}

	n.cpuCountReserved = cpuCountReserved
	n.TrackChange(NodeCPUCountReservedChange)
}

func (n *Node) GetRAMBytesReserved() uint64 {
	return n.ramBytesReserved
}

func (n *Node) SetRAMBytesReserved(ramBytesReserved uint64) {
	if ramBytesReserved == n.ramBytesReserved {
		return
	}

	n.ramBytesReserved = ramBytesReserved
	n.TrackChange(NodeRAMBytesReservedChange)
}

func (n *Node) GetDiskBytesReserved() uint64 {
	return n.diskBytesReserved
}

func (n *Node) SetDiskBytesReserved(diskBytesReserved uint64) {
	if diskBytesReserved == n.diskBytesReserved {
		return
	}

	n.diskBytesReserved = diskBytesReserved
	n.TrackChange(NodeDiskBytesReservedChange)
}

type NodeFilter struct {
	id        *uuid.UUID
	machineID *string
	arch      *string
	nodePool  *string
}

func NewNodeFilter() *NodeFilter {
	return &NodeFilter{}
}

func (f *NodeFilter) clone() *NodeFilter {
	clone := *f
	return &clone
}

func (f *NodeFilter) WithID(id uuid.UUID) *NodeFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *NodeFilter) HasID() bool {
	return f.id != nil
}

func (f *NodeFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *NodeFilter) WithMachineID(machineID string) *NodeFilter {
	result := f.clone()
	result.machineID = &machineID

	return result
}

func (f *NodeFilter) HasMachineID() bool {
	return f.machineID != nil
}

func (f *NodeFilter) GetMachineID() string {
	return pointer.DerefOrZero(f.machineID)
}

func (f *NodeFilter) WithArch(arch string) *NodeFilter {
	result := f.clone()
	result.arch = &arch

	return result
}

func (f *NodeFilter) HasArch() bool {
	return f.arch != nil
}

func (f *NodeFilter) GetArch() string {
	return pointer.DerefOrZero(f.arch)
}

func (f *NodeFilter) WithNodePool(nodePool string) *NodeFilter {
	result := f.clone()
	result.nodePool = &nodePool

	return result
}

func (f *NodeFilter) HasNodePool() bool {
	return f.nodePool != nil
}

func (f *NodeFilter) GetNodePool() string {
	return pointer.DerefOrZero(f.nodePool)
}

var (
	ErrNodeNotFound         = errors.New("node not found")
	ErrNodeMachineIDTaken   = errors.New("a node with this machine id has already joined")
	ErrNodeAddressTaken     = errors.New("a node with this address has already joined")
	ErrInsufficientCapacity = errors.New("no node with sufficient capacity")
)

type SchedulingFilter struct {
	NodePool        string
	SchedulingGroup string
	Arch            string
	CPUCount        uint32
	RAMBytes        uint64
	DiskBytes       uint64
	NodeID          *uuid.UUID
}

type NodeRepository interface {
	Any(ctx context.Context, filter *NodeFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NodeFilter) (*Node, error)
	First(ctx context.Context, filter *NodeFilter) (*Node, error)
	FindNodeForScheduling(ctx context.Context, filter SchedulingFilter) (*Node, error)
	List(ctx context.Context, filter *NodeFilter) ([]*Node, error)
	ListNodePools(ctx context.Context) ([]string, error)
	Insert(node *Node)
	Update(node *Node)
}
