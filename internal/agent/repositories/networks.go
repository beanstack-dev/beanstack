package repositories

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/google/uuid"
)

type NetworkChange int

const (
	NetworkDnsModeChange NetworkChange = iota
	NetworkDnsNameserversChange
	NetworkConfigVersionChange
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

type NetworkKind string

const (
	NetworkKindVlan  NetworkKind = "vlan"
	NetworkKindVxlan NetworkKind = "vxlan"
	NetworkKindLocal NetworkKind = "local"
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

type VxlanDetails struct {
	Vni uint32 `json:"vni"`
}

func NewVxlanDetails(vni uint32) *VxlanDetails {
	return &VxlanDetails{
		Vni: vni,
	}
}

func (d *VxlanDetails) IsDirty() bool {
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
	change.List[NetworkChange]

	kind    NetworkKind
	details NetworkDetails

	natEnabled bool
	subnet     string
	ipamMode   IpamMode

	dnsMode        DnsMode
	dnsNameservers []string

	configVersion uint64
}

func kindOf(details NetworkDetails) NetworkKind {
	switch details.(type) {
	case *VlanDetails:
		return NetworkKindVlan
	case *VxlanDetails:
		return NetworkKindVxlan
	case *LocalDetails:
		return NetworkKindLocal
	default:
		logging.Logger.Panicf("unsupported network details: %q", reflect.TypeOf(details).Name())
		return ""
	}
}

func NewNetwork(id uuid.UUID, details NetworkDetails, natEnabled bool, subnet string, ipamMode IpamMode, dnsMode DnsMode, dnsNameservers []string, configVersion uint64) *Network {
	return &Network{
		Base:           NewBaseWithId(id),
		List:           change.NewChanges[NetworkChange](),
		kind:           kindOf(details),
		details:        details,
		natEnabled:     natEnabled,
		subnet:         subnet,
		ipamMode:       ipamMode,
		dnsMode:        dnsMode,
		dnsNameservers: dnsNameservers,
		configVersion:  configVersion,
	}
}

func NewNetworkFromDB(details NetworkDetails, natEnabled bool, subnet string, ipamMode IpamMode, dnsMode DnsMode, dnsNameservers []string, configVersion uint64, base Base) *Network {
	return &Network{
		Base:           base,
		List:           change.NewChanges[NetworkChange](),
		kind:           kindOf(details),
		details:        details,
		natEnabled:     natEnabled,
		subnet:         subnet,
		ipamMode:       ipamMode,
		dnsMode:        dnsMode,
		dnsNameservers: dnsNameservers,
		configVersion:  configVersion,
	}
}

func (n *Network) GetKind() NetworkKind {
	return n.kind
}

func (n *Network) GetSegmentId() (uint32, error) {
	switch details := n.details.(type) {
	case *VlanDetails:
		return details.VlanId, nil

	case *LocalDetails:
		return details.SegmentId, nil

	case *VxlanDetails:
		return 0, fmt.Errorf("vxlan transport is not yet implemented (network vni %d)", details.Vni)

	default:
		return 0, fmt.Errorf("unknown network kind %q", n.kind)
	}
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

func (n *Network) SetDnsMode(dnsMode DnsMode) {
	if n.dnsMode == dnsMode {
		return
	}

	n.dnsMode = dnsMode
	n.TrackChange(NetworkDnsModeChange)
}

func (n *Network) GetDnsNameservers() []string {
	return n.dnsNameservers
}

func (n *Network) SetDnsNameservers(dnsNameservers []string) {
	if slices.Equal(n.dnsNameservers, dnsNameservers) {
		return
	}

	n.dnsNameservers = dnsNameservers
	n.TrackChange(NetworkDnsNameserversChange)
}

func (n *Network) GetConfigVersion() uint64 {
	return n.configVersion
}

func (n *Network) SetConfigVersion(configVersion uint64) {
	if n.configVersion == configVersion {
		return
	}

	n.configVersion = configVersion
	n.TrackChange(NetworkConfigVersionChange)
}

type NetworkFilter struct {
	id *uuid.UUID
}

func NewNetworkFilter() *NetworkFilter {
	return &NetworkFilter{}
}

func (f *NetworkFilter) clone() *NetworkFilter {
	clone := *f
	return &clone
}

func (f *NetworkFilter) WithId(id uuid.UUID) *NetworkFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *NetworkFilter) HasId() bool {
	return f.id != nil
}

func (f *NetworkFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

var ErrNetworkNotFound = errors.New("network not found")

type NetworkRepository interface {
	Any(ctx context.Context, filter *NetworkFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NetworkFilter) (*Network, error)
	First(ctx context.Context, filter *NetworkFilter) (*Network, error)
	Find(ctx context.Context, id uuid.UUID) (*Network, error)
	Insert(network *Network)
	Update(network *Network)
	Delete(network *Network)
}
