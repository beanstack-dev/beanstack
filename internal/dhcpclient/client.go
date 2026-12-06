package dhcpclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/The127/go-clock"
	"github.com/insomniacslk/dhcp/dhcpv4/nclient4"
	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

const (
	defaultLeaseTime = time.Hour
	retryInterval    = 5 * time.Second
)

type Logger interface {
	Debugf(format string, args ...any)
	Infof(format string, args ...any)
	Warnf(format string, args ...any)
	Errorf(format string, args ...any)
}

type DNSSink interface {
	SetNameservers(interfaceName string, addresses []net.IP)
}

type client struct {
	logger         Logger
	clock          clock.Service
	interfaceName  string
	requestTimeout time.Duration
	dnsSink        DNSSink

	link    netlink.Link
	address *net.IPNet
	gateway net.IP
}

func Run(ctx context.Context, logger Logger, clk clock.Service, interfaceNames []string, requestTimeout time.Duration, dnsSink DNSSink) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	errs := make(chan error, len(interfaceNames))

	var wg sync.WaitGroup

	for _, interfaceName := range interfaceNames {
		wg.Add(1)

		go func() {
			defer wg.Done()

			c := &client{
				logger:         logger,
				clock:          clk,
				interfaceName:  interfaceName,
				requestTimeout: requestTimeout,
				dnsSink:        dnsSink,
			}

			err := c.run(ctx)
			if err != nil {
				errs <- err

				cancel()
			}
		}()

		wg.Add(1)

		go func() {
			defer wg.Done()

			c := &client6{
				logger:         logger,
				interfaceName:  interfaceName,
				requestTimeout: requestTimeout,
			}

			// a v6 failure must never take v4 down with it: dhcp is the
			// baseline delivery mechanism for guests with no cloud-init.
			err := c.run(ctx)
			if err != nil {
				logger.Warnf("dhcpv6 on %s gave up: %s", interfaceName, err)
			}
		}()
	}

	wg.Wait()
	close(errs)

	return <-errs
}

func (c *client) run(ctx context.Context) error {
	link, err := netlink.LinkByName(c.interfaceName)
	if err != nil {
		return fmt.Errorf("getting interface %s: %w", c.interfaceName, err)
	}

	c.link = link

	for {
		lease, err := c.acquire(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}

			c.logger.Warnf("acquiring a lease on %s: %s", c.interfaceName, err)

			if !sleep(ctx, retryInterval) {
				return nil
			}

			continue
		}

		err = c.applyLease(lease)
		if err != nil {
			return err
		}

		if !c.hold(ctx, lease) {
			return nil
		}

		err = c.deconfigure()
		if err != nil {
			return err
		}
	}
}

func (c *client) hold(ctx context.Context, lease *nclient4.Lease) bool {
	for {
		leaseTime := lease.ACK.IPAddressLeaseTime(defaultLeaseTime)
		expiry := lease.CreationTime.Add(leaseTime)
		renewAt := lease.CreationTime.Add(lease.ACK.IPAddressRenewalTime(leaseTime / 2))

		if !sleepUntil(ctx, c.clock, renewAt) {
			return false
		}

		renewed, err := c.renew(ctx, lease)
		if err == nil {
			err = c.applyLease(renewed)
			if err != nil {
				c.logger.Errorf("applying renewed lease on %s: %s", c.interfaceName, err)
				return true
			}

			lease = renewed

			continue
		}

		if ctx.Err() != nil {
			return false
		}

		var nak *nclient4.ErrNak
		if errors.As(err, &nak) {
			c.logger.Infof("lease on %s was rejected, starting over: %s", c.interfaceName, err)
			return true
		}

		c.logger.Warnf("renewing the lease on %s: %s", c.interfaceName, err)

		if !c.clock.Now().Before(expiry) {
			c.logger.Warnf("lease on %s expired, starting over", c.interfaceName)
			return true
		}

		if !sleep(ctx, retryInterval) {
			return false
		}
	}
}

func (c *client) acquire(ctx context.Context) (*nclient4.Lease, error) {
	client, err := nclient4.New(c.interfaceName, nclient4.WithTimeout(c.requestTimeout))
	if err != nil {
		return nil, fmt.Errorf("creating dhcp client: %w", err)
	}

	defer func() {
		err := client.Close()
		if err != nil {
			c.logger.Debugf("closing dhcp client on %s: %s", c.interfaceName, err)
		}
	}()

	return client.Request(ctx)
}

func (c *client) renew(ctx context.Context, lease *nclient4.Lease) (*nclient4.Lease, error) {
	client, err := nclient4.New(c.interfaceName, nclient4.WithTimeout(c.requestTimeout))
	if err != nil {
		return nil, fmt.Errorf("creating dhcp client: %w", err)
	}

	defer func() {
		err := client.Close()
		if err != nil {
			c.logger.Debugf("closing dhcp client on %s: %s", c.interfaceName, err)
		}
	}()

	return client.Renew(ctx, lease)
}

func (c *client) applyLease(lease *nclient4.Lease) error {
	mask := lease.ACK.SubnetMask()
	if mask == nil {
		return fmt.Errorf("lease for %s carries no subnet mask", c.interfaceName)
	}

	address := &net.IPNet{IP: lease.ACK.YourIPAddr, Mask: mask}

	if !sameAddress(c.address, address) {
		err := c.setAddress(address)
		if err != nil {
			return err
		}
	}

	nameservers := lease.ACK.DNS()
	if c.dnsSink != nil && len(nameservers) > 0 {
		c.dnsSink.SetNameservers(c.interfaceName, nameservers)
	}

	routers := lease.ACK.Router()
	if len(routers) == 0 || c.gateway.Equal(routers[0]) {
		return nil
	}

	gateway := routers[0]

	err := netlink.RouteReplace(&netlink.Route{
		LinkIndex: c.link.Attrs().Index,
		Gw:        gateway,
	})
	if err != nil {
		return fmt.Errorf("routing %s through %s: %w", c.interfaceName, gateway, err)
	}

	c.gateway = gateway
	c.logger.Infof("routing %s through %s", c.interfaceName, gateway)

	return nil
}

func (c *client) addressLabel() (string, error) {
	label := c.interfaceName + ":bs"
	if len(label) > 15 {
		return "", fmt.Errorf("address label %q exceeds the kernel's 15 character limit", label)
	}

	return label, nil
}

func (c *client) setAddress(address *net.IPNet) error {
	label, err := c.addressLabel()
	if err != nil {
		return err
	}

	existing, err := netlink.AddrList(c.link, netlink.FAMILY_V4)
	if err != nil {
		return fmt.Errorf("listing addresses on %s: %w", c.interfaceName, err)
	}

	for _, addr := range existing {
		if addr.Label != label {
			continue
		}

		if sameAddress(addr.IPNet, address) {
			continue
		}

		err = netlink.AddrDel(c.link, &addr)
		if err != nil && !errors.Is(err, unix.EADDRNOTAVAIL) {
			return fmt.Errorf("removing %s from %s: %w", addr.IPNet, c.interfaceName, err)
		}

		c.logger.Infof("removed %s from %s", addr.IPNet, c.interfaceName)
	}

	err = netlink.AddrReplace(c.link, &netlink.Addr{IPNet: address, Label: label})
	if err != nil {
		return fmt.Errorf("adding %s to %s: %w", address, c.interfaceName, err)
	}

	c.address = address
	c.logger.Infof("configured %s on %s", address, c.interfaceName)

	return nil
}

func (c *client) deconfigure() error {
	if c.gateway != nil {
		err := netlink.RouteDel(&netlink.Route{
			LinkIndex: c.link.Attrs().Index,
			Gw:        c.gateway,
		})
		if err != nil && !errors.Is(err, unix.ESRCH) {
			return fmt.Errorf("removing the route through %s on %s: %w", c.gateway, c.interfaceName, err)
		}

		c.gateway = nil
	}

	if c.address != nil {
		err := netlink.AddrDel(c.link, &netlink.Addr{IPNet: c.address})
		if err != nil && !errors.Is(err, unix.EADDRNOTAVAIL) {
			return fmt.Errorf("removing %s from %s: %w", c.address, c.interfaceName, err)
		}

		c.logger.Infof("removed %s from %s", c.address, c.interfaceName)
		c.address = nil
	}

	return nil
}

func sameAddress(a *net.IPNet, b *net.IPNet) bool {
	if a == nil || b == nil {
		return false
	}

	return a.IP.Equal(b.IP) && bytes.Equal(a.Mask, b.Mask)
}

func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false

	case <-timer.C:
		return true
	}
}

func sleepUntil(ctx context.Context, clk clock.Service, t time.Time) bool {
	d := t.Sub(clk.Now())
	if d <= 0 {
		return true
	}

	return sleep(ctx, d)
}
