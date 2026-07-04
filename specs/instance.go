package specs

import (
	"fmt"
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
	Id string `yaml:"id"`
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

	if other.Kind != i.Kind {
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

	default:
		return i, fmt.Errorf("unknown instance kind: %q", i.Kind)
	}

	return i, nil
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

	return u
}
