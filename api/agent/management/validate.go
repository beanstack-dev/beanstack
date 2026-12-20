package management

import (
	"beanstack/api/types"
	"beanstack/internal/shared/violations"
	"fmt"
)

func validateMachineSpec(spec *types.MachineSpec) error {
	var v violations.List

	v.RequirePositive("cpu_cores", uint64(spec.GetCpuCores()))
	v.RequirePositive("ram_bytes", spec.GetRamBytes())
	v.RequirePositive("disk_bytes", spec.GetDiskBytes())

	return v.Err()
}

func validateNetworkInfo(info *types.VmNetworkInfo) error {
	var v violations.List

	v.RequireUUID("adapter_id", info.GetAdapterId())
	v.RequireUUID("network_id", info.GetNetworkId())
	v.RequireMACAddress("mac_address", info.GetMacAddress())

	if info.GetDetails() == nil {
		v.Add("details", "must be set")
	}

	v.RequirePrefixIfSet("subnet", info.GetSubnet())
	v.RequireIPAddresses("fixed_addresses", info.GetFixedAddresses())
	v.RequireIPAddresses("floating_addresses", info.GetFloatingAddresses())
	v.RequireSpecifiedEnum("ipam_mode", int32(info.GetIpamMode()), types.IpamMode_name)
	v.RequireSpecifiedEnum("dns_mode", int32(info.GetDnsMode()), types.DnsMode_name)
	v.RequireIPAddresses("dns_nameservers", info.GetDnsNameservers())

	return v.Err()
}

func validateVolumeInfo(info *types.VmVolumeInfo) error {
	var v violations.List

	v.RequireUUID("volume_id", info.GetVolumeId())
	v.RequireUUID("pool_id", info.GetPoolId())
	v.RequireSpecifiedEnum("content", int32(info.GetContent()), types.VolumeContent_name)

	if info.GetDriver() == nil {
		v.Add("driver", "must be set")
	}

	return v.Err()
}

func addNetworkInfos(v *violations.List, infos []*types.VmNetworkInfo) {
	for index, info := range infos {
		v.AddNested(fmt.Sprintf("networks[%d]", index), validateNetworkInfo(info))
	}
}

func addVolumeInfos(v *violations.List, infos []*types.VmVolumeInfo) {
	for index, info := range infos {
		v.AddNested(fmt.Sprintf("volumes[%d]", index), validateVolumeInfo(info))
	}
}

func addMachineSpec(v *violations.List, spec *types.MachineSpec) {
	v.AddNested("machine_spec", validateMachineSpec(spec))
}
