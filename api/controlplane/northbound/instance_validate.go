package northbound

import (
	"beanstack/internal/shared/interceptors"
	"fmt"
	"net"

	"github.com/google/uuid"
)

func (req *CreateInstanceRequest) Validate() error {
	var v interceptors.Violations

	if id := req.GetId(); id != "" {
		if _, err := uuid.Parse(id); err != nil {
			v.Add("id", "must be a valid UUID")
		}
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

	case *CreateInstanceRequest_ContainerDetails:
		// process and user are optional and fall back to the image's own defaults

	case *CreateInstanceRequest_VmDetails:
		// no additional required fields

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
	}

	return v.Err()
}
