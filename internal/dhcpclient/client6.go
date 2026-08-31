package dhcpclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/insomniacslk/dhcp/dhcpv6"
	"github.com/insomniacslk/dhcp/dhcpv6/nclient6"
	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

const defaultLease6Time = time.Hour

type client6 struct {
	logger         Logger
	interfaceName  string
	requestTimeout time.Duration

	link    netlink.Link
	address *net.IPNet
}

func (c *client6) run(ctx context.Context) error {
	link, err := netlink.LinkByName(c.interfaceName)
	if err != nil {
		return fmt.Errorf("getting interface %s: %w", c.interfaceName, err)
	}
	c.link = link

	for {
		prefixLength, ok := c.waitForAdvertisedPrefix(ctx)
		if !ok {
			return nil
		}

		address, lifetime, err := c.acquire(ctx, prefixLength)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}

			c.logger.Warnf("acquiring an ipv6 lease on %s: %s", c.interfaceName, err)

			if !sleep(ctx, retryInterval) {
				return nil
			}

			continue
		}

		err = c.setAddress(address)
		if err != nil {
			return err
		}

		if !sleep(ctx, lifetime/2) {
			return nil
		}
	}
}

// dhcpv6 only runs where a router said it should, and the router's
// advertisement is what puts an on-link prefix on the interface, so its
// presence is the signal that asking is worthwhile at all. Its length is also
// the length the lease has to be configured with: dhcpv6 itself says nothing
// about the prefix, and a bare host address would collide with the same
// address configured on-link by cloud-init.
func (c *client6) waitForAdvertisedPrefix(ctx context.Context) (int, bool) {
	for {
		routes, err := netlink.RouteList(c.link, netlink.FAMILY_V6)
		if err == nil {
			for _, route := range routes {
				if route.Dst == nil || route.Dst.IP.IsLinkLocalUnicast() {
					continue
				}

				ones, _ := route.Dst.Mask.Size()

				return ones, true
			}
		}

		if !sleep(ctx, retryInterval) {
			return 0, false
		}
	}
}

func (c *client6) acquire(ctx context.Context, prefixLength int) (*net.IPNet, time.Duration, error) {
	client, err := nclient6.New(c.interfaceName, nclient6.WithTimeout(c.requestTimeout))
	if err != nil {
		return nil, 0, fmt.Errorf("creating dhcpv6 client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer client.Close()

	advertise, err := client.Solicit(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("soliciting: %w", err)
	}

	reply, err := client.Request(ctx, advertise)
	if err != nil {
		return nil, 0, fmt.Errorf("requesting: %w", err)
	}

	return leasedAddress(reply, prefixLength)
}

func leasedAddress(reply *dhcpv6.Message, prefixLength int) (*net.IPNet, time.Duration, error) {
	assignment := reply.Options.OneIANA()
	if assignment == nil {
		return nil, 0, fmt.Errorf("reply carries no ia_na")
	}

	addresses := assignment.Options.Addresses()
	if len(addresses) == 0 {
		return nil, 0, fmt.Errorf("reply carries no address")
	}

	lifetime := addresses[0].ValidLifetime
	if lifetime <= 0 {
		lifetime = defaultLease6Time
	}

	address := &net.IPNet{
		IP:   addresses[0].IPv6Addr,
		Mask: net.CIDRMask(prefixLength, 128),
	}

	return address, lifetime, nil
}

func (c *client6) setAddress(address *net.IPNet) error {
	if sameAddress(c.address, address) {
		return nil
	}

	if c.address != nil {
		err := netlink.AddrDel(c.link, &netlink.Addr{IPNet: c.address})
		if err != nil && !errors.Is(err, unix.EADDRNOTAVAIL) {
			return fmt.Errorf("removing %s from %s: %w", c.address, c.interfaceName, err)
		}
	}

	err := netlink.AddrReplace(c.link, &netlink.Addr{IPNet: address})
	if err != nil {
		return fmt.Errorf("adding %s to %s: %w", address, c.interfaceName, err)
	}

	c.address = address
	c.logger.Infof("configured %s on %s", address, c.interfaceName)

	return nil
}
