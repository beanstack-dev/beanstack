package bpf

import (
	"errors"
	"fmt"
	"io"
	"syscall"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
)

type Manager interface {
	AttachTCX(iface int) error
	AttachXDP(iface int) error
	RemoveTCX(iface int) error
	RemoveXDP(iface int) error
	io.Closer
}

type manager struct {
	objs *proxyObjects
}

func New() Manager {
	return &manager{}
}

func (m *manager) Close() error {
	if m.objs != nil {
		return m.objs.Close()
	}

	return nil
}

func (m *manager) RemoveTCX(iface int) error {
	return m.unpin(fmt.Sprintf("/sys/fs/bpf/tcx-%d", iface))
}

func (m *manager) RemoveXDP(iface int) error {
	return m.unpin(fmt.Sprintf("/sys/fs/bpf/xdp-%d", iface))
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

func (m *manager) AttachTCX(iface int) error {
	err := m.load()
	if err != nil {
		return err
	}

	pinName := fmt.Sprintf("/sys/fs/bpf/tcx-%d", iface)

	tcxLink, err := link.LoadPinnedLink(pinName, nil)
	switch {
	case err == nil:
		{
			defer tcxLink.Close()

			err := tcxLink.Update(m.objs.RedirectToMetadataService)
			if err != nil {
				return fmt.Errorf("updating tcx prog: %w", err)
			}

			return nil
		}
	case errors.Is(err, syscall.ENOENT):
		{
			tcxLink, err := link.AttachTCX(link.TCXOptions{
				Program:   m.objs.RedirectToMetadataService,
				Interface: iface,
				Attach:    ebpf.AttachTCXIngress,
			})
			if err != nil {
				return fmt.Errorf("updating tcx prog: %w", err)
			}

			defer tcxLink.Close()

			err = tcxLink.Pin(pinName)
			if err != nil {
				return fmt.Errorf("pinning tcx prog: %w", err)
			}

			return nil
		}
	default:
		return err
	}
}

func (m *manager) AttachXDP(iface int) error {
	err := m.load()
	if err != nil {
		return err
	}

	pinName := fmt.Sprintf("/sys/fs/bpf/xdp-%d", iface)

	xdpLink, err := link.LoadPinnedLink(pinName, nil)
	switch {
	case err == nil:
		{
			defer xdpLink.Close()

			err := xdpLink.Update(m.objs.InterceptMetadataService)
			if err != nil {
				return fmt.Errorf("updating xdp prog: %w", err)
			}

			return nil
		}
	case errors.Is(err, syscall.ENOENT):
		{
			xdpLink, err := link.AttachXDP(link.XDPOptions{
				Program:   m.objs.InterceptMetadataService,
				Interface: iface,
			})
			if err != nil {
				return fmt.Errorf("updating xdp prog: %w", err)
			}

			defer xdpLink.Close()

			err = xdpLink.Pin(pinName)
			if err != nil {
				return fmt.Errorf("pinning xdp prog: %w", err)
			}

			return nil
		}
	default:
		return err
	}
}

func (m *manager) load() error {
	if m.objs != nil {
		return nil
	}

	var objs proxyObjects

	err := loadProxyObjects(&objs, nil)
	if err != nil {
		return fmt.Errorf("loading ebpf objects into kernel: %w", err)
	}

	m.objs = &objs

	return nil
}
