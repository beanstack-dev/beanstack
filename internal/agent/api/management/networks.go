package management

import (
	protoTypes "beanstack/api/types"
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/repositories"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

func networkInfosOf(infos []*protoTypes.VmNetworkInfo) ([]commands.NetworkInfo, error) {
	networkInfos := make([]commands.NetworkInfo, 0, len(infos))

	for _, info := range infos {
		networkInfo, err := networkInfoOf(info)
		if err != nil {
			return nil, err
		}

		networkInfos = append(networkInfos, networkInfo)
	}

	return networkInfos, nil
}

func networkInfoOf(info *protoTypes.VmNetworkInfo) (commands.NetworkInfo, error) {
	networkID, err := uuid.Parse(info.GetNetworkId())
	if err != nil {
		return commands.NetworkInfo{}, fmt.Errorf("resolving network: parsing network id %q: %w", info.GetNetworkId(), err)
	}

	details, err := networkDetailsFromWire(info)
	if err != nil {
		return commands.NetworkInfo{}, fmt.Errorf("resolving network: %w", err)
	}

	ipamMode, err := ipamModeFromWire(info.GetIpamMode())
	if err != nil {
		return commands.NetworkInfo{}, fmt.Errorf("resolving network: %w", err)
	}

	dnsMode, err := dnsModeFromWire(info.GetDnsMode())
	if err != nil {
		return commands.NetworkInfo{}, fmt.Errorf("resolving network: %w", err)
	}

	adapterID, err := uuid.Parse(info.GetAdapterId())
	if err != nil {
		return commands.NetworkInfo{}, fmt.Errorf("invalid adapter id %q: %w", info.GetAdapterId(), err)
	}

	return commands.NetworkInfo{
		AdapterID:            adapterID,
		AdapterConfigVersion: info.GetAdapterConfigVersion(),
		NetworkID:            networkID,
		MACAddress:           info.GetMacAddress(),
		Details:              details,
		NATEnabled:           info.GetNatEnabled(),
		Subnet:               info.GetSubnet(),
		FixedAddresses:       info.GetFixedAddresses(),
		FloatingAddresses:    info.GetFloatingAddresses(),
		IPAMMode:             ipamMode,
		DNSMode:              dnsMode,
		DNSNameservers:       info.GetDnsNameservers(),
		ConfigVersion:        info.GetConfigVersion(),
	}, nil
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
