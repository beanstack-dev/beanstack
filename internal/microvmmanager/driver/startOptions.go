package driver

type StartOptions struct {
	CpuCount   uint32
	MemorySize uint64

	// DiskSize, if non-zero, resizes the root disk file and runs resize2fs on it before boot
	// (there's no cloud-init in a direct-kernel-boot microvm to grow the filesystem itself).
	DiskSize uint64

	ReadonlyDisk bool

	Kernel  string
	Cmdline string

	NetworkAdapters []NetworkAdapter

	OemStrings []string
}
