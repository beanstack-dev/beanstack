package management

import (
	protoTypes "beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

func resolveNetwork(ctx context.Context, dbContext db.Context, networkInfo *protoTypes.VmNetworkInfo) (*repositories.Network, error) {
	networkID, err := uuid.Parse(networkInfo.GetNetworkId())
	if err != nil {
		return nil, fmt.Errorf("parsing network id %q: %w", networkInfo.GetNetworkId(), err)
	}

	network, err := dbContext.Networks().FirstOrNil(ctx, repositories.NewNetworkFilter().WithID(networkID))
	if err != nil {
		return nil, fmt.Errorf("getting network %s from database: %w", networkID, err)
	}

	if network != nil {
		if networkInfo.GetConfigVersion() < network.GetConfigVersion() {
			return network, nil
		}

		dnsMode, err := dnsModeFromWire(networkInfo.GetDnsMode())
		if err != nil {
			return nil, err
		}

		network.SetDNSMode(dnsMode)
		network.SetDNSNameservers(networkInfo.GetDnsNameservers())
		network.SetConfigVersion(networkInfo.GetConfigVersion())
		dbContext.Networks().Update(network)

		return network, nil
	}

	details, err := networkDetailsFromWire(networkInfo)
	if err != nil {
		return nil, err
	}

	ipamMode, err := ipamModeFromWire(networkInfo.GetIpamMode())
	if err != nil {
		return nil, err
	}

	dnsMode, err := dnsModeFromWire(networkInfo.GetDnsMode())
	if err != nil {
		return nil, err
	}

	network = repositories.NewNetwork(networkID, details, networkInfo.GetNatEnabled(), networkInfo.GetSubnet(), ipamMode, dnsMode, networkInfo.GetDnsNameservers(), networkInfo.GetConfigVersion())
	dbContext.Networks().Insert(network)

	return network, nil
}

func ipamModeFromWire(mode protoTypes.IpamMode) (repositories.IpamMode, error) {
	switch mode {
	case protoTypes.IpamMode_IPAM_MODE_AUTO:
		return repositories.IpamModeAuto, nil

	case protoTypes.IpamMode_IPAM_MODE_MANUAL:
		return repositories.IpamModeManual, nil

	case protoTypes.IpamMode_IPAM_MODE_UNMANAGED:
		return repositories.IpamModeUnmanaged, nil

	default:
		return "", fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func dnsModeFromWire(mode protoTypes.DnsMode) (repositories.DNSMode, error) {
	switch mode {
	case protoTypes.DnsMode_DNS_MODE_DEFAULT:
		return repositories.DNSModeDefault, nil

	case protoTypes.DnsMode_DNS_MODE_NONE:
		return repositories.DNSModeNone, nil

	case protoTypes.DnsMode_DNS_MODE_CUSTOM:
		return repositories.DNSModeCustom, nil

	default:
		return "", fmt.Errorf("unknown dns mode: %s", mode)
	}
}

func networkDetailsFromWire(networkInfo *protoTypes.VmNetworkInfo) (repositories.NetworkDetails, error) {
	switch details := networkInfo.GetDetails().(type) {
	case *protoTypes.VmNetworkInfo_Vlan:
		return repositories.NewVlanDetails(details.Vlan.GetVlanId()), nil

	case *protoTypes.VmNetworkInfo_Vxlan:
		return repositories.NewVxlanDetails(details.Vxlan.GetVni()), nil

	case *protoTypes.VmNetworkInfo_Local:
		return repositories.NewLocalDetails(details.Local.GetSegmentId()), nil

	default:
		return nil, errors.New("network info is missing transport details")
	}
}
