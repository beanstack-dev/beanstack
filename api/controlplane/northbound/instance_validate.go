package northbound

import (
	"beanstack/internal/shared/violations"
	"fmt"
	"net"
	"net/netip"

	"gopkg.in/yaml.v3"
)

const cloudInitMetaViolation = "must be a yaml mapping, cloud-init meta-data is a set of keys"

func cloudInitMetaIsMapping(meta string) bool {
	if meta == "" {
		return true
	}

	parsed := map[string]any{}
	err := yaml.Unmarshal([]byte(meta), &parsed)

	return err == nil
}

func (req *CreateInstanceRequest) Validate() error {
	var v violations.List

	err := validateID(req.GetId())
	if err != nil {
		v.Add("id", err.Error())
	}

	err = validateName(req.GetName(), req.GetId())
	if err != nil {
		v.Add("name", err.Error())
	}

	if req.GetArch() == "" {
		v.Add("arch", "must not be empty")
	}

	if req.GetImage() == "" {
		v.Add("image", "must not be empty")
	}

	if req.GetMachineSpec().GetCpuCores() == 0 {
		v.Add("machine_spec.cpu_cores", "must be greater than 0")
	}

	if req.GetMachineSpec().GetRamBytes() == 0 {
		v.Add("machine_spec.ram_bytes", "must be greater than 0")
	}

	if req.GetMachineSpec().GetDiskBytes() == 0 {
		v.Add("machine_spec.disk_bytes", "must be greater than 0")
	}

	switch d := req.GetDetails().(type) {
	case *CreateInstanceRequest_MicroVmDetails:
		if d.MicroVmDetails.GetKernel() == "" {
			v.Add("micro_vm_details.kernel", "must not be empty")
		}

		if !cloudInitMetaIsMapping(d.MicroVmDetails.GetCloudInit().GetMeta()) {
			v.Add("micro_vm_details.cloud_init.meta", cloudInitMetaViolation)
		}

	case *CreateInstanceRequest_ContainerDetails:
		// process and user are optional and fall back to the image's own defaults

	case *CreateInstanceRequest_VmDetails:
		if !cloudInitMetaIsMapping(d.VmDetails.GetCloudInit().GetMeta()) {
			v.Add("vm_details.cloud_init.meta", cloudInitMetaViolation)
		}

	default:
		v.Add("details", "exactly one of vm_details, micro_vm_details, container_details is required")
	}

	seen := make(map[string]bool, len(req.GetNetworks()))
	for i, n := range req.GetNetworks() {
		identifier := n.GetId()
		if identifier == "" {
			identifier = n.GetName()
		}

		switch {
		case n.GetId() != "" && n.GetName() != "":
			v.Add(fmt.Sprintf("networks[%d]", i), "must specify only one of id or name")
		case identifier == "":
			v.Add(fmt.Sprintf("networks[%d]", i), "must specify id or name")
		case seen[identifier]:
			v.Add(fmt.Sprintf("networks[%d]", i), fmt.Sprintf("duplicate network reference %q", identifier))
		default:
			seen[identifier] = true
		}

		if mac := n.GetMacAddress(); mac == "" {
			v.Add(fmt.Sprintf("networks[%d].mac_address", i), "must not be empty")
		} else if _, err := net.ParseMAC(mac); err != nil {
			v.Add(fmt.Sprintf("networks[%d].mac_address", i), "must be a valid MAC address")
		}

		seenAddresses := make(map[string]bool, len(n.GetAddresses()))
		for j, address := range n.GetAddresses() {
			if address == "" {
				continue
			}

			field := fmt.Sprintf("networks[%d].addresses[%d]", i, j)
			if _, err := netip.ParseAddr(address); err != nil {
				v.Add(field, "must be a valid IP address")
				continue
			}

			if seenAddresses[address] {
				v.Add(field, fmt.Sprintf("duplicate address %q", address))
			}

			seenAddresses[address] = true
		}

		seenAliases := make(map[string]bool, len(n.GetAliases()))
		for j, alias := range n.GetAliases() {
			field := fmt.Sprintf("networks[%d].aliases[%d]", i, j)
			if !validDNSLabel(alias) {
				v.Add(field, "must be a dns label: lowercase letters, digits and hyphens, not at the edges, at most 63 characters")
				continue
			}

			if seenAliases[alias] {
				v.Add(field, fmt.Sprintf("duplicate alias %q", alias))
			}

			seenAliases[alias] = true
		}
	}

	return v.Err()
}

func validDNSLabel(label string) bool {
	if label == "" || len(label) > 63 {
		return false
	}

	for i := 0; i < len(label); i++ {
		c := label[i]
		switch {
		case c >= 'a' && c <= 'z':
		case c >= '0' && c <= '9':
		case c == '-':
			if i == 0 || i == len(label)-1 {
				return false
			}
		default:
			return false
		}
	}

	return true
}

func (req *ModifyInstanceRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *InspectInstanceRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *GetStatusRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *StartInstanceRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *RestartInstanceRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *StopInstanceRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *DeleteInstanceRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *OpenSerialConsoleRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}
