package bpf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
)

type Manager interface {
	AttachVmTCX(iface int) error
	AttachVmXDP(iface int) error
	RemoveVmTCX(iface int) error
	RemoveVmXDP(iface int) error
	io.Closer
}

type manager struct {
	objs *proxyObjects
}

var Instance *manager

func Init() {
	Instance = &manager{}
}

func (m *manager) Close() error {
	if m.objs != nil {
		return m.objs.Close()
	}

	return nil
}

type Options struct {
	InterfaceIndex         uint32
	MetadataAddressIpv4    net.IP
	MacAddress             net.HardwareAddr
	SourceAddressBase      net.IP
	DestinationAddressBase net.IP
}

func (m *manager) Configure(opts Options) error {
	if m.objs != nil {
		return errors.New("already configured")
	}

	spec, err := loadProxy()
	if err != nil {
		return err
	}

	if metaAddrV4 := opts.MetadataAddressIpv4.To4(); metaAddrV4 != nil {
		metadataAddrIpv4Constant := spec.Variables["metadata_addr_ipv4"]
		err := metadataAddrIpv4Constant.Set(binary.NativeEndian.Uint32(metaAddrV4))
		if err != nil {
			return fmt.Errorf("setting metadata ipv4 address: %w", err)
		}
	}

	var objs proxyObjects
	err = spec.LoadAndAssign(&objs, nil)
	if err != nil {
		return fmt.Errorf("loading ebpf objects: %w", err)
	}

	m.objs = &objs

	if len(opts.SourceAddressBase) != 16 {
		return fmt.Errorf("invalid source base address %s", opts.SourceAddressBase)
	}

	if len(opts.DestinationAddressBase) != 16 {
		return fmt.Errorf("invalid destination base address %s", opts.DestinationAddressBase)
	}

	cfg := proxyMetaConfig{
		Iface:     opts.InterfaceIndex,
		MacAddr:   [6]uint8(opts.MacAddress),
		SaddrBase: [16]uint8(opts.SourceAddressBase),
		DaddrBase: [16]uint8(opts.DestinationAddressBase),
	}

	err = m.objs.MetadataServiceConfig.Update(uint32(0), cfg, 0)
	if err != nil {
		return fmt.Errorf("updating ebpf cfg map: %w", err)
	}

	err = attachNetkit(int(opts.InterfaceIndex), m.objs.RedirectFromMetadataService, ebpf.AttachNetkitPeer, "/sys/fs/bpf/beanstack/metadata-peer")
	if err != nil {
		return fmt.Errorf("attaching metadata tcx prog: %w", err)
	}

	err = attachNetkit(int(opts.InterfaceIndex), m.objs.NkPrimary, ebpf.AttachNetkitPrimary, "/sys/fs/bpf/beanstack/metadata-primary")
	if err != nil {
		return fmt.Errorf("attaching metadata tcx prog: %w", err)
	}

	return nil
}

func (m *manager) RemoveVmTCX(iface int) error {
	return m.unpin(fmt.Sprintf("/sys/fs/bpf/beanstack/%d-tcx", iface))
}

func (m *manager) RemoveVmXDP(iface int) error {
	return m.unpin(fmt.Sprintf("/sys/fs/bpf/beanstack/%d-xdp", iface))
}

func (m *manager) unpin(path string) error {
	xdpLink, err := link.LoadPinnedLink(path, nil)
	if errors.Is(err, syscall.ENOENT) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("opening %s: %w", path, err)
	}

	defer xdpLink.Close()

	err = xdpLink.Unpin()
	if err != nil {
		return fmt.Errorf("unpinning xdp prog: %w", err)
	}

	return nil

}

func (m *manager) AttachVmTCX(iface int) error {
	pinName := fmt.Sprintf("/sys/fs/bpf/beanstack/%d-tcx", iface)
	err := attachTcx(iface, m.objs.RedirectToMetadataService, ebpf.AttachTCXIngress, pinName)
	if err != nil {
		return fmt.Errorf("attaching tcx program to vm interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) AttachVmXDP(iface int) error {
	pinName := fmt.Sprintf("/sys/fs/bpf/beanstack/%d-xdp", iface)

	err := attachXdp(iface, m.objs.InstanceAddrResponder, pinName)
	if err != nil {
		return fmt.Errorf("attaching xdp program to vm interface %d: %w", iface, err)
	}

	return nil
}

func attachTcx(iface int, prog *ebpf.Program, attach ebpf.AttachType, pin string) error {
	tcxLink, err := link.LoadPinnedLink(pin, nil)
	switch {
	case err == nil:
		{
			defer tcxLink.Close()

			err := tcxLink.Update(prog)
			if err != nil {
				return fmt.Errorf("updating tcx prog: %w", err)
			}

			return nil
		}
	case errors.Is(err, syscall.ENOENT):
		{
			tcxLink, err := link.AttachTCX(link.TCXOptions{
				Program:   prog,
				Interface: iface,
				Attach:    attach,
			})
			if err != nil {
				return fmt.Errorf("updating tcx prog: %w", err)
			}

			defer tcxLink.Close()

			err = ensureBeanstackBpfDir()
			if err != nil {
				return err
			}

			err = tcxLink.Pin(pin)
			if err != nil {
				return fmt.Errorf("pinning tcx prog: %w", err)
			}

			return nil
		}
	default:
		return err
	}
}

func attachNetkit(iface int, prog *ebpf.Program, attach ebpf.AttachType, pin string) error {
	tcxLink, err := link.LoadPinnedLink(pin, nil)
	switch {
	case err == nil:
		{
			defer tcxLink.Close()

			err := tcxLink.Update(prog)
			if err != nil {
				return fmt.Errorf("updating tcx prog: %w", err)
			}

			return nil
		}
	case errors.Is(err, syscall.ENOENT):
		{
			tcxLink, err := link.AttachNetkit(link.NetkitOptions{
				Interface: int(iface),
				Program:   prog,
				Attach:    attach,
			})

			if err != nil {
				return fmt.Errorf("updating tcx prog: %w", err)
			}

			defer tcxLink.Close()

			err = ensureBeanstackBpfDir()
			if err != nil {
				return err
			}

			err = tcxLink.Pin(pin)
			if err != nil {
				return fmt.Errorf("pinning tcx prog: %w", err)
			}

			return nil
		}
	default:
		return err
	}
}

func attachXdp(iface int, prog *ebpf.Program, pin string) error {
	xdpLink, err := link.LoadPinnedLink(pin, nil)
	switch {
	case err == nil:
		{
			defer xdpLink.Close()

			err := xdpLink.Update(prog)
			if err != nil {
				return fmt.Errorf("updating xdp prog: %w", err)
			}

			return nil
		}
	case errors.Is(err, syscall.ENOENT):
		{
			xdpLink, err := link.AttachXDP(link.XDPOptions{
				Program:   prog,
				Interface: iface,
			})
			if err != nil {
				return fmt.Errorf("updating xdp prog: %w", err)
			}

			defer xdpLink.Close()

			err = ensureBeanstackBpfDir()
			if err != nil {
				return err
			}

			err = xdpLink.Pin(pin)
			if err != nil {
				return fmt.Errorf("pinning xdp prog: %w", err)
			}

			return nil
		}
	default:
		return err
	}
}

func ensureBeanstackBpfDir() error {
	err := os.Mkdir("/sys/fs/bpf/beanstack", 0755)
	if err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("creating /sys/fs/bpf/beanstack: %w", err)
	}

	return nil
}
