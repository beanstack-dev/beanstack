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
		prefixes, ok := c.waitForAdvertisedPrefixes(ctx)
		if !ok {
			return nil
		}

		leased, lifetime, err := c.acquire(ctx)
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

		address, ok := addressInAdvertisedPrefix(leased, prefixes)
		if !ok {
			c.logger.Warnf("leased %s on %s lies in no advertised prefix", leased, c.interfaceName)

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

func (c *client6) waitForAdvertisedPrefixes(ctx context.Context) ([]*net.IPNet, bool) {
	for {
		routes, err := netlink.RouteList(c.link, netlink.FAMILY_V6)
		if err == nil {
			prefixes := []*net.IPNet{}

			for _, route := range routes {
				if route.Dst == nil || route.Dst.IP.IsLinkLocalUnicast() {
					continue
				}

				ones, _ := route.Dst.Mask.Size()
				if ones == 0 {
					continue
				}

				prefixes = append(prefixes, route.Dst)
			}

			if len(prefixes) > 0 {
				return prefixes, true
			}
		}

		if !sleep(ctx, retryInterval) {
			return nil, false
		}
	}
}

func addressInAdvertisedPrefix(address net.IP, prefixes []*net.IPNet) (*net.IPNet, bool) {
	var longest *net.IPNet

	longestOnes := 0

	for _, prefix := range prefixes {
		ones, bits := prefix.Mask.Size()
		if ones == 0 || ones == bits {
			continue
		}

		if !prefix.Contains(address) {
			continue
		}

		if ones > longestOnes {
			longest = prefix
			longestOnes = ones
		}
	}

	if longest == nil {
		return nil, false
	}

	return &net.IPNet{IP: address, Mask: longest.Mask}, true
}

func (c *client6) acquire(ctx context.Context) (net.IP, time.Duration, error) {
	client, err := nclient6.New(c.interfaceName, nclient6.WithTimeout(c.requestTimeout))
	if err != nil {
		return nil, 0, fmt.Errorf("creating dhcpv6 client: %w", err)
	}

	defer func() {
		err := client.Close()
		if err != nil {
			c.logger.Debugf("closing dhcpv6 client on %s: %s", c.interfaceName, err)
		}
	}()

	advertise, err := client.Solicit(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("soliciting: %w", err)
	}

	reply, err := client.Request(ctx, advertise)
	if err != nil {
		return nil, 0, fmt.Errorf("requesting: %w", err)
	}

	return leasedAddress(reply)
}

func leasedAddress(reply *dhcpv6.Message) (net.IP, time.Duration, error) {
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

	return addresses[0].IPv6Addr, lifetime, nil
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
