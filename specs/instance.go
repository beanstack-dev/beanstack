package specs

import (
	"fmt"
	"strings"

	"beanstack/internal/utils/pointer"

	"github.com/dustin/go-humanize"
	"gopkg.in/yaml.v3"
)

func cloudInitMetaIsMapping(cloudInit *CloudInit) bool {
	meta := pointer.DerefOrZero(pointer.DerefOrZero(cloudInit).Metadata)
	if meta == "" {
		return true
	}

	parsed := map[string]any{}
	err := yaml.Unmarshal([]byte(meta), &parsed)

	return err == nil
}

type InstanceKind string

const (
	InstanceKindContainer InstanceKind = "container"
	InstanceKindMicroVM   InstanceKind = "microvm"
	InstanceKindVM        InstanceKind = "vm"
)

type SchedulingInfo struct {
	NodePool        *string `yaml:"nodePool" json:"nodePool"`
	SchedulingGroup *string `yaml:"schedulingGroup" json:"schedulingGroup"`
}

func (s SchedulingInfo) Merge(other SchedulingInfo) SchedulingInfo {
	if other.NodePool != nil {
		s.NodePool = other.NodePool
	}

	if other.SchedulingGroup != nil {
		s.SchedulingGroup = other.SchedulingGroup
	}

	return s
}

type Resources struct {
	Cpu    *uint32 `yaml:"cpu,omitempty" json:"cpu,omitempty"`
	Memory *string `yaml:"memory,omitempty" json:"memory,omitempty"`
	Disk   *string `yaml:"disk,omitempty" json:"disk,omitempty"`
}

func (r Resources) Merge(other Resources) Resources {
	if other.Cpu != nil {
		r.Cpu = other.Cpu
	}

	if other.Memory != nil {
		r.Memory = other.Memory
	}

	if other.Disk != nil {
		r.Disk = other.Disk
	}

	return r
}

type ImageInfo struct {
	Url  string  `yaml:"url" json:"url"`
	Hash *string `yaml:"hash,omitempty" json:"hash,omitempty"`
}

func (i ImageInfo) Merge(other ImageInfo) ImageInfo {
	if other.Url != "" {
		i.Url = other.Url
	}

	if other.Hash != nil {
		i.Hash = other.Hash
	}

	return i
}

type RootFs struct {
	Readonly *bool `yaml:"readonly,omitempty" json:"readonly,omitempty"`
}

func (r RootFs) Merge(other RootFs) RootFs {
	if other.Readonly != nil {
		r.Readonly = other.Readonly
	}

	return r
}

type Network struct {
	Id        string   `yaml:"id,omitempty" json:"id,omitempty"`
	Name      string   `yaml:"name,omitempty" json:"name,omitempty"`
	Addresses []string `yaml:"addresses,omitempty" json:"addresses,omitempty"`
	Aliases   []string `yaml:"aliases,omitempty" json:"aliases,omitempty"`
}

type InstanceSpec struct {
	Id   *string      `yaml:"id,omitempty" json:"id,omitempty"`
	Name *string      `yaml:"name,omitempty" json:"name,omitempty"`
	Kind InstanceKind `yaml:"kind" json:"kind"`
	Arch *string      `yaml:"arch" json:"arch"`

	Image      *string        `yaml:"image" json:"image"`
	Scheduling SchedulingInfo `yaml:"scheduling" json:"scheduling"`

	Resources Resources `yaml:"resources" json:"resources"`
	RootFs    RootFs    `yaml:"rootfs" json:"rootfs"`

	Networks []Network `yaml:"networks" json:"networks"`

	VmDetails        *VmSpec        `yaml:"vm,omitempty" json:"vm,omitempty"`
	MicroVmDetails   *MicroVmSpec   `yaml:"microvm,omitempty" json:"microvm,omitempty"`
	ContainerDetails *ContainerSpec `yaml:"container,omitempty" json:"container,omitempty"`
}

func (i InstanceSpec) Merge(other InstanceSpec) (InstanceSpec, error) {
	if other.Id != nil {
		i.Id = other.Id
	}

	if other.Name != nil {
		i.Name = other.Name
	}

	if i.Kind == "" {
		i.Kind = other.Kind
	} else if other.Kind != "" && other.Kind != i.Kind {
		return i, fmt.Errorf("cannot merge instances with different kinds")
	}

	if other.Arch != nil {
		i.Arch = other.Arch
	}

	if other.Image != nil {
		i.Image = other.Image
	}
	i.Scheduling = i.Scheduling.Merge(other.Scheduling)

	i.Resources = i.Resources.Merge(other.Resources)
	i.RootFs = i.RootFs.Merge(other.RootFs)

	if other.Networks != nil {
		i.Networks = other.Networks
	}

	switch i.Kind {
	case InstanceKindVM:
		i.VmDetails = i.VmDetails.Merge(other.VmDetails)

	case InstanceKindContainer:
		i.ContainerDetails = i.ContainerDetails.Merge(other.ContainerDetails)

	case InstanceKindMicroVM:
		i.MicroVmDetails = i.MicroVmDetails.Merge(other.MicroVmDetails)
	}

	return i, nil
}

type violations []string

func (v *violations) add(format string, args ...any) {
	*v = append(*v, fmt.Sprintf(format, args...))
}

func (v violations) err() error {
	if len(v) == 0 {
		return nil
	}

	return fmt.Errorf("invalid instance spec:\n  - %s", strings.Join(v, "\n  - "))
}

func (i InstanceSpec) Validate() error {
	var v violations

	switch i.Kind {
	case InstanceKindVM, InstanceKindContainer, InstanceKindMicroVM:
	case "":
		v.add("kind is required")
	default:
		v.add("kind: unknown kind %q", i.Kind)
	}

	if i.Arch == nil || *i.Arch == "" {
		v.add("arch is required")
	}

	if i.Image == nil || *i.Image == "" {
		v.add("image is required")
	}

	if i.Resources.Cpu == nil || *i.Resources.Cpu == 0 {
		v.add("resources.cpu must be greater than 0")
	}

	if i.Resources.Memory == nil || *i.Resources.Memory == "" {
		v.add("resources.memory is required")
	} else if _, err := humanize.ParseBytes(*i.Resources.Memory); err != nil {
		v.add("resources.memory: %v", err)
	}

	if i.Resources.Disk == nil || *i.Resources.Disk == "" {
		v.add("resources.disk is required")
	} else if _, err := humanize.ParseBytes(*i.Resources.Disk); err != nil {
		v.add("resources.disk: %v", err)
	}

	for index, network := range i.Networks {
		switch {
		case network.Id != "" && network.Name != "":
			v.add("networks[%d]: must specify only one of id or name", index)
		case network.Id == "" && network.Name == "":
			v.add("networks[%d]: must specify id or name", index)
		}

		for aliasIndex, alias := range network.Aliases {
			if !validDnsLabel(alias) {
				v.add("networks[%d].aliases[%d]: must be a dns label: lowercase letters, digits and hyphens, not at the edges, at most 63 characters", index, aliasIndex)
			}
		}
	}

	switch i.Kind {
	case InstanceKindContainer:
		if i.ContainerDetails == nil {
			v.add("container is required for kind %q", i.Kind)
		}

	case InstanceKindMicroVM:
		if i.MicroVmDetails == nil || i.MicroVmDetails.Kernel == "" {
			v.add("microvm.kernel is required for kind %q", i.Kind)
		}

		if i.MicroVmDetails != nil && !cloudInitMetaIsMapping(i.MicroVmDetails.CloudInit) {
			v.add("microvm.cloudInit.metadata must be a yaml mapping, cloud-init meta-data is a set of keys")
		}

	case InstanceKindVM:
		if i.VmDetails != nil && !cloudInitMetaIsMapping(i.VmDetails.CloudInit) {
			v.add("vm.cloudInit.metadata must be a yaml mapping, cloud-init meta-data is a set of keys")
		}
	}

	return v.err()
}

func validDnsLabel(label string) bool {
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

type VmSpec struct {
	CloudInit *CloudInit `yaml:"cloudInit,omitempty" json:"cloudInit,omitempty"`
}

func (v *VmSpec) Merge(other *VmSpec) *VmSpec {
	if v == nil {
		return other
	}

	if other == nil {
		return v
	}

	v.CloudInit = v.CloudInit.Merge(other.CloudInit)

	return v
}

type CloudInit struct {
	Metadata *string `yaml:"metadata" json:"metadata"`
	Vendor   *string `yaml:"vendor" json:"vendor"`
	User     *string `yaml:"user" json:"user"`
	Network  *string `yaml:"network" json:"network"`
}

func (c *CloudInit) Merge(other *CloudInit) *CloudInit {
	if c == nil {
		return other
	}

	if other == nil {
		return c
	}

	if other.Metadata != nil {
		c.Metadata = other.Metadata
	}

	if other.Vendor != nil {
		c.Vendor = other.Vendor
	}

	if other.User != nil {
		c.User = other.User
	}

	if other.Network != nil {
		c.Network = other.Network
	}

	return c
}

type MicroVmSpec struct {
	Kernel    string     `yaml:"kernel" json:"kernel"`
	CloudInit *CloudInit `yaml:"cloudInit,omitempty" json:"cloudInit,omitempty"`
}

func (m *MicroVmSpec) Merge(other *MicroVmSpec) *MicroVmSpec {
	if m == nil {
		return other
	}

	if other == nil {
		return m
	}

	if other.Kernel != "" {
		m.Kernel = other.Kernel
	}

	m.CloudInit = m.CloudInit.Merge(other.CloudInit)

	return m
}

type ContainerSpec struct {
	Process *Process `yaml:"process,omitempty" json:"process,omitempty"`
}

func (c *ContainerSpec) Merge(other *ContainerSpec) *ContainerSpec {
	if c == nil {
		return other
	}

	if other == nil {
		return c
	}

	c.Process = c.Process.Merge(other.Process)

	return c
}

type Process struct {
	Args            []string          `yaml:"args" json:"args"`
	Env             map[string]string `yaml:"env" json:"env"`
	Cwd             string            `yaml:"cwd" json:"cwd"`
	Terminal        *bool             `yaml:"terminal" json:"terminal"`
	NoNewPrivileges *bool             `yaml:"noNewPrivileges" json:"noNewPrivileges"`
}

func (p *Process) Merge(other *Process) *Process {
	if p == nil {
		return other
	}

	if other == nil {
		return p
	}

	if other.Args != nil {
		p.Args = other.Args
	}

	if other.Env != nil {
		p.Env = other.Env
	}

	if other.Cwd != "" {
		p.Cwd = other.Cwd
	}

	if other.Terminal != nil {
		p.Terminal = other.Terminal
	}

	if other.NoNewPrivileges != nil {
		p.NoNewPrivileges = other.NoNewPrivileges
	}

	return p
}
