package northbound

import (
	"beanstack/api/types"
	"beanstack/internal/shared/violations"
	"fmt"
	"net"
	"net/netip"

	"github.com/google/uuid"
)

func (req *ModifyNetworkRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	if req.Name == nil && req.GetDns() == nil {
		v.Add("name", "at least one of name or dns must be set")
	}

	if req.Name != nil {
		if *req.Name == "" {
			v.Add("name", "must not be empty")
		} else if _, err := uuid.Parse(*req.Name); err == nil {
			v.Add("name", "must not be a uuid")
		}
	}

	if dns := req.GetDns(); dns != nil {
		err := validateEnumValue(int32(dns.GetDnsMode()), types.DnsMode_name, "dns mode")
		if err != nil {
			v.Add("dns.dns_mode", err.Error())
		}

		if dns.GetDnsMode() == types.DnsMode_DNS_MODE_CUSTOM {
			if len(dns.GetDnsNameservers()) == 0 {
				v.Add("dns.dns_nameservers", "must not be empty when dns_mode is DNS_MODE_CUSTOM")
			}
		} else if len(dns.GetDnsNameservers()) > 0 {
			v.Add("dns.dns_nameservers", "must be empty unless dns_mode is DNS_MODE_CUSTOM")
		}

		seenNameservers := make(map[string]bool, len(dns.GetDnsNameservers()))
		for i, nameserver := range dns.GetDnsNameservers() {
			field := fmt.Sprintf("dns.dns_nameservers[%d]", i)

			address, err := netip.ParseAddr(nameserver)
			if err != nil || !address.Is4() {
				v.Add(field, "must be a valid IPv4 address")
				continue
			}

			if seenNameservers[nameserver] {
				v.Add(field, fmt.Sprintf("duplicate nameserver %q", nameserver))
			}

			seenNameservers[nameserver] = true
		}
	}

	return v.Err()
}

func (req *CreateNetworkRequest) Validate() error {
	var v violations.List

	err := validateID(req.GetId())
	if err != nil {
		v.Add("id", err.Error())
	}

	err = validateName(req.GetName(), req.GetId())
	if err != nil {
		v.Add("name", err.Error())
	}

	err = validateEnumValue(int32(req.GetIpamMode()), types.IpamMode_name, "ipam mode")
	if err != nil {
		v.Add("ipam_mode", err.Error())
	}

	_, isLocal := req.GetTransport().(*CreateNetworkRequest_Local)
	if req.GetNode() != "" && !isLocal {
		v.Add("node", "must be empty unless transport is local")
	}

	switch transport := req.GetTransport().(type) {
	case *CreateNetworkRequest_Vlan:
		vlanID := transport.Vlan.GetVlanId()
		if vlanID < 1 || vlanID > 4094 {
			v.Add("transport.vlan.vlan_id", "must be between 1 and 4094")
		}

	case *CreateNetworkRequest_Vxlan:
		switch transport.Vxlan.GetFdb().(type) {
		case *VxlanTransport_Vtep, *VxlanTransport_Evpn:

		case nil:
			v.Add("transport.vxlan.fdb", "must be specified")

		default:
			v.Add("transport.vxlan.fdb", "must be a known fdb mode")
		}

	case *CreateNetworkRequest_Local:

	case nil:
		v.Add("transport", "must be specified")

	default:
		v.Add("transport", "must be a known transport")
	}

	err = validateEnumValue(int32(req.GetDnsMode()), types.DnsMode_name, "dns mode")
	if err != nil {
		v.Add("dns_mode", err.Error())
	}

	if req.GetDnsMode() == types.DnsMode_DNS_MODE_CUSTOM {
		if len(req.GetDnsNameservers()) == 0 {
			v.Add("dns_nameservers", "must not be empty when dns_mode is DNS_MODE_CUSTOM")
		}

		if req.GetSubnet() == "" {
			v.Add("dns_mode", "must not be DNS_MODE_CUSTOM when subnet is empty, nameservers are delivered via dhcp which needs a subnet")
		}
	} else if len(req.GetDnsNameservers()) > 0 {
		v.Add("dns_nameservers", "must be empty unless dns_mode is DNS_MODE_CUSTOM")
	}

	seenNameservers := make(map[string]bool, len(req.GetDnsNameservers()))
	for i, nameserver := range req.GetDnsNameservers() {
		field := fmt.Sprintf("dns_nameservers[%d]", i)

		address, err := netip.ParseAddr(nameserver)
		if err != nil || !address.Is4() {
			v.Add(field, "must be a valid IPv4 address")
			continue
		}

		if seenNameservers[nameserver] {
			v.Add(field, fmt.Sprintf("duplicate nameserver %q", nameserver))
		}

		seenNameservers[nameserver] = true
	}

	if req.GetSubnet() == "" {
		if req.GetNatEnabled() {
			v.Add("subnet", "must not be empty when nat_enabled is true")
		}

		if req.GetIpamMode() == types.IpamMode_IPAM_MODE_AUTO {
			v.Add("subnet", "must not be empty when ipam_mode is IPAM_MODE_AUTO")
		}
	} else if _, _, err := net.ParseCIDR(req.GetSubnet()); err != nil {
		v.Add("subnet", "must be a valid CIDR")
	}

	if req.GetIpamMode() == types.IpamMode_IPAM_MODE_UNMANAGED {
		if req.GetSubnet() != "" {
			v.Add("subnet", "must be empty when ipam_mode is IPAM_MODE_UNMANAGED")
		}

		if req.GetNatEnabled() {
			v.Add("nat_enabled", "must be false when ipam_mode is IPAM_MODE_UNMANAGED")
		}

		if req.GetDnsMode() != types.DnsMode_DNS_MODE_DEFAULT {
			v.Add("dns_mode", "must be DNS_MODE_DEFAULT when ipam_mode is IPAM_MODE_UNMANAGED, beanstack owns no addressing on an unmanaged network")
		}
	}

	return v.Err()
}

func (req *DeleteNetworkRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *InspectNetworkRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}
