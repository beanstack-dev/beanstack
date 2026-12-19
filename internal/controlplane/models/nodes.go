package models

import (
	"beanstack/internal/utils/change"
	"errors"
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

func (n *Node) Reserve(cpuCount uint32, ramBytes uint64, diskBytes uint64) error {
	if n.cpuCountReserved+cpuCount > n.cpuCount ||
		n.ramBytesReserved+ramBytes > n.ramBytes ||
		n.diskBytesReserved+diskBytes > n.diskBytes {
		return ErrInsufficientCapacity
	}

	n.SetCPUCountReserved(n.cpuCountReserved + cpuCount)
	n.SetRAMBytesReserved(n.ramBytesReserved + ramBytes)
	n.SetDiskBytesReserved(n.diskBytesReserved + diskBytes)

	return nil
}

var (
	ErrNodeNotFound         = errors.New("node not found")
	ErrNodeMachineIDTaken   = errors.New("a node with this machine id has already joined")
	ErrNodeAddressTaken     = errors.New("a node with this address has already joined")
	ErrInsufficientCapacity = errors.New("no node with sufficient capacity")
)

var ErrNodeInUse = errors.New("node is still in use")

var ErrNodeUnreachable = errors.New("the node could not be reached")
