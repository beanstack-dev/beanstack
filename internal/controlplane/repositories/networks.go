package repositories

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"reflect"

	"github.com/google/uuid"
)

type NetworkKind string

const (
	NetworkKindVlan      NetworkKind = "vlan"
	NetworkKindVxlanVtep NetworkKind = "vxlan_vtep"
	NetworkKindVxlanEvpn NetworkKind = "vxlan_evpn"
	NetworkKindLocal     NetworkKind = "local"
)

type IpamMode string

const (
	IpamModeAuto      IpamMode = "auto"
	IpamModeManual    IpamMode = "manual"
	IpamModeUnmanaged IpamMode = "unmanaged"
)

type DnsMode string

const (
	DnsModeDefault DnsMode = "default"
	DnsModeNone    DnsMode = "none"
	DnsModeCustom  DnsMode = "custom"
)

type NetworkDetails interface {
	IsDirty() bool
}

type VlanDetails struct {
	VlanId uint32 `json:"vlanId"`
}

func NewVlanDetails(vlanId uint32) *VlanDetails {
	return &VlanDetails{
		VlanId: vlanId,
	}
}

func (d *VlanDetails) IsDirty() bool {
	return false
}

type VxlanVtepDetails struct {
	Vni uint32 `json:"vni"`
}

func NewVxlanVtepDetails(vni uint32) *VxlanVtepDetails {
	return &VxlanVtepDetails{
		Vni: vni,
	}
}

func (d *VxlanVtepDetails) IsDirty() bool {
	return false
}

type VxlanEvpnDetails struct {
	Vni uint32 `json:"vni"`
}

func NewVxlanEvpnDetails(vni uint32) *VxlanEvpnDetails {
	return &VxlanEvpnDetails{
		Vni: vni,
	}
}

func (d *VxlanEvpnDetails) IsDirty() bool {
	return false
}

type LocalDetails struct {
	SegmentId uint32 `json:"segmentId"`
}

func NewLocalDetails(segmentId uint32) *LocalDetails {
	return &LocalDetails{
		SegmentId: segmentId,
	}
}

func (d *LocalDetails) IsDirty() bool {
	return false
}

type Network struct {
	Base
	name string

	kind    NetworkKind
	details NetworkDetails

	natEnabled bool
	subnet     string
	ipamMode   IpamMode

	dnsMode        DnsMode
	dnsNameservers []string

	nodeId *uuid.UUID
}

func kindOf(details NetworkDetails) NetworkKind {
	switch details.(type) {
	case *VlanDetails:
		return NetworkKindVlan
	case *VxlanVtepDetails:
		return NetworkKindVxlanVtep
	case *VxlanEvpnDetails:
		return NetworkKindVxlanEvpn
	case *LocalDetails:
		return NetworkKindLocal
	default:
		logging.Logger.Panicf("unsupported network details: %q", reflect.TypeOf(details).Name())
		return ""
	}
}

func NewNetwork(id uuid.UUID, name string, details NetworkDetails, natEnabled bool, subnet string, ipamMode IpamMode, dnsMode DnsMode, dnsNameservers []string, nodeId *uuid.UUID) *Network {
	return &Network{
		Base:           NewBaseWithId(id),
		name:           name,
		kind:           kindOf(details),
		details:        details,
		natEnabled:     natEnabled,
		subnet:         subnet,
		ipamMode:       ipamMode,
		dnsMode:        dnsMode,
		dnsNameservers: dnsNameservers,
		nodeId:         nodeId,
	}
}

func NewNetworkFromDB(name string, details NetworkDetails, natEnabled bool, subnet string, ipamMode IpamMode, dnsMode DnsMode, dnsNameservers []string, nodeId *uuid.UUID, base Base) *Network {
	return &Network{
		Base:           base,
		name:           name,
		kind:           kindOf(details),
		details:        details,
		natEnabled:     natEnabled,
		subnet:         subnet,
		ipamMode:       ipamMode,
		dnsMode:        dnsMode,
		dnsNameservers: dnsNameservers,
		nodeId:         nodeId,
	}
}

func (n *Network) GetName() string {
	return n.name
}

func (n *Network) GetKind() NetworkKind {
	return n.kind
}

func (n *Network) GetDetails() NetworkDetails {
	return n.details
}

func (n *Network) GetNatEnabled() bool {
	return n.natEnabled
}

func (n *Network) GetSubnet() string {
	return n.subnet
}

func (n *Network) GetIpamMode() IpamMode {
	return n.ipamMode
}

func (n *Network) GetDnsMode() DnsMode {
	return n.dnsMode
}

func (n *Network) GetDnsNameservers() []string {
	return n.dnsNameservers
}

func (n *Network) GetNodeId() *uuid.UUID {
	return n.nodeId
}

type NetworkFilter struct {
	ids  *[]uuid.UUID
	name *string
}

func NewNetworkFilter() *NetworkFilter {
	return &NetworkFilter{}
}

func (f *NetworkFilter) Clone() *NetworkFilter {
	clone := *f
	return &clone
}

func (f *NetworkFilter) WithId(id uuid.UUID) *NetworkFilter {
	result := f.Clone()
	result.ids = &[]uuid.UUID{id}
	return result
}

func (f *NetworkFilter) WithIds(ids []uuid.UUID) *NetworkFilter {
	result := f.Clone()
	result.ids = &ids
	return result
}

func (f *NetworkFilter) HasIds() bool {
	return f.ids != nil
}

func (f *NetworkFilter) GetIds() []uuid.UUID {
	return pointer.DerefOrZero(f.ids)
}

func (f *NetworkFilter) WithName(name string) *NetworkFilter {
	result := f.Clone()
	result.name = &name
	return result
}

func (f *NetworkFilter) HasName() bool {
	return f.name != nil
}

func (f *NetworkFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
}

var ErrNetworkNotFound = errors.New("network not found")

type NetworkRepository interface {
	Any(ctx context.Context, filter *NetworkFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NetworkFilter) (*Network, error)
	First(ctx context.Context, filter *NetworkFilter) (*Network, error)
	Find(ctx context.Context, id uuid.UUID) (*Network, error)
	List(ctx context.Context, filter *NetworkFilter) ([]*Network, error)
	Insert(network *Network)
	Delete(network *Network)
}
