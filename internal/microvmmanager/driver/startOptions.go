package driver

type StartOptions struct {
	CPUCount   uint32
	MemorySize uint64

	// DiskSize, if non-zero, resizes the root disk file and runs resize2fs on it before boot
	// (there's no cloud-init in a direct-kernel-boot microvm to grow the filesystem itself).
	DiskSize uint64

	ReadonlyDisk bool

	Kernel    string
	Initramfs string
	Cmdline   string

	CloudInit     CloudInit
	ImageMetadata string

	Volumes []VolumeOptions

	NetworkAdapters []NetworkAdapter

	OemStrings []string
}

type VolumeOptions struct {
	Serial string
	Path   string
}
