package specs

import (
	"fmt"
	"strings"

	"github.com/dustin/go-humanize"
)

type InstanceKind string

const (
	InstanceKindContainer InstanceKind = "container"
	InstanceKindMicroVM   InstanceKind = "microvm"
	InstanceKindVM        InstanceKind = "vm"
)

type SchedulingInfo struct {
	NodePool        *string `yaml:"nodePool"`
	SchedulingGroup *string `yaml:"schedulingGroup"`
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
	Cpu    *uint32 `yaml:"cpu,omitempty"`
	Memory *string `yaml:"memory,omitempty"`
	Disk   *string `yaml:"disk,omitempty"`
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
	Url  string  `yaml:"url"`
	Hash *string `yaml:"hash,omitempty"`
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
	Readonly *bool `yaml:"readonly,omitempty"`
}

func (r RootFs) Merge(other RootFs) RootFs {
	if other.Readonly != nil {
		r.Readonly = other.Readonly
	}

	return r
}

type Network struct {
	Id        string   `yaml:"id"`
	Addresses []string `yaml:"addresses,omitempty"`
}

type InstanceSpec struct {
	Id   *string      `yaml:"id,omitempty"`
	Name *string      `yaml:"name,omitempty"`
	Kind InstanceKind `yaml:"kind"`
	Arch *string      `yaml:"arch"`

	Image      *string        `yaml:"image"`
	Scheduling SchedulingInfo `yaml:"scheduling"`

	Resources Resources `yaml:"resources"`
	RootFs    RootFs    `yaml:"rootfs"`

	Networks []Network `yaml:"networks"`

	VmDetails        *VmSpec        `yaml:"vm,omitempty"`
	MicroVmDetails   *MicroVmSpec   `yaml:"microvm,omitempty"`
	ContainerDetails *ContainerSpec `yaml:"container,omitempty"`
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

	switch i.Kind {
	case InstanceKindContainer:
		if i.ContainerDetails == nil {
			v.add("container is required for kind %q", i.Kind)
		}

	case InstanceKindMicroVM:
		if i.MicroVmDetails == nil || i.MicroVmDetails.Kernel == "" {
			v.add("microvm.kernel is required for kind %q", i.Kind)
		}
	}

	return v.err()
}

type VmSpec struct {
	CloudInit *CloudInit `yaml:"cloudInit,omitempty"`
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
	Metadata *string `yaml:"metadata"`
	Vendor   *string `yaml:"vendor"`
	User     *string `yaml:"user"`
	Network  *string `yaml:"network"`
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
	Kernel string `yaml:"kernel"`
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

	return m
}

type ContainerSpec struct {
	Hostname string   `yaml:"hostname"`
	Process  *Process `yaml:"process,omitempty"`
	User     *User    `yaml:"user,omitempty"`
}

func (c *ContainerSpec) Merge(other *ContainerSpec) *ContainerSpec {
	if c == nil {
		return other
	}

	if other == nil {
		return c
	}

	if other.Hostname != "" {
		c.Hostname = other.Hostname
	}

	c.Process = c.Process.Merge(other.Process)
	c.User = c.User.Merge(other.User)

	return c
}

type Process struct {
	Args            []string          `yaml:"args"`
	Env             map[string]string `yaml:"env"`
	Cwd             string            `yaml:"cwd"`
	Terminal        *bool             `yaml:"terminal"`
	NoNewPrivileges *bool             `yaml:"noNewPrivileges"`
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

type User struct {
	Uid uint32 `yaml:"uid"`
	Gid uint32 `yaml:"gid"`
}

func (u *User) Merge(other *User) *User {
	if u == nil {
		return other
	}

	if other == nil {
		return u
	}

	if other.Uid != 0 {
		u.Uid = other.Uid
	}

	if other.Gid != 0 {
		u.Gid = other.Gid
	}

	return u
}
