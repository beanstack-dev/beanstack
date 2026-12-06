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
	NetworkDNSModeChange NetworkChange = iota
	NetworkDNSNameserversChange
	NetworkConfigVersionChange
)

type IpamMode string

const (
	IpamModeAuto      IpamMode = "auto"
	IpamModeManual    IpamMode = "manual"
	IpamModeUnmanaged IpamMode = "unmanaged"
)

type DNSMode string

const (
	DNSModeDefault DNSMode = "default"
	DNSModeNone    DNSMode = "none"
	DNSModeCustom  DNSMode = "custom"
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
	VlanID uint32 `json:"vlanId"`
}

func NewVlanDetails(vlanID uint32) *VlanDetails {
	return &VlanDetails{
		VlanID: vlanID,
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
	SegmentID uint32 `json:"segmentId"`
}

func NewLocalDetails(segmentID uint32) *LocalDetails {
	return &LocalDetails{
		SegmentID: segmentID,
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

	dnsMode        DNSMode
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

func NewNetwork(id uuid.UUID, details NetworkDetails, natEnabled bool, subnet string, ipamMode IpamMode, dnsMode DNSMode, dnsNameservers []string, configVersion uint64) *Network {
	return &Network{
		Base:           NewBaseWithID(id),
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

func NewNetworkFromDB(details NetworkDetails, natEnabled bool, subnet string, ipamMode IpamMode, dnsMode DNSMode, dnsNameservers []string, configVersion uint64, base Base) *Network {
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

func (n *Network) GetSegmentID() (uint32, error) {
	switch details := n.details.(type) {
	case *VlanDetails:
		return details.VlanID, nil

	case *LocalDetails:
		return details.SegmentID, nil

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

func (n *Network) GetDNSMode() DNSMode {
	return n.dnsMode
}

func (n *Network) SetDNSMode(dnsMode DNSMode) {
	if n.dnsMode == dnsMode {
		return
	}

	n.dnsMode = dnsMode
	n.TrackChange(NetworkDNSModeChange)
}

func (n *Network) GetDNSNameservers() []string {
	return n.dnsNameservers
}

func (n *Network) SetDNSNameservers(dnsNameservers []string) {
	if slices.Equal(n.dnsNameservers, dnsNameservers) {
		return
	}

	n.dnsNameservers = dnsNameservers
	n.TrackChange(NetworkDNSNameserversChange)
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

func (f *NetworkFilter) WithID(id uuid.UUID) *NetworkFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *NetworkFilter) HasID() bool {
	return f.id != nil
}

func (f *NetworkFilter) GetID() uuid.UUID {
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
