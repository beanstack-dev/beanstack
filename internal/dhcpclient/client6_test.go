package dhcpclient

import (
	"net"
	"testing"
	"time"

	"github.com/insomniacslk/dhcp/dhcpv6"
)

func replyWith(options ...dhcpv6.Option) *dhcpv6.Message {
	reply := &dhcpv6.Message{MessageType: dhcpv6.MessageTypeReply}
	for _, option := range options {
		reply.AddOption(option)
	}

	return reply
}

func assignment(address string, lifetime time.Duration) *dhcpv6.OptIANA {
	iana := &dhcpv6.OptIANA{IaId: [4]byte{1, 2, 3, 4}}
	iana.Options.Add(&dhcpv6.OptIAAddress{
		IPv6Addr:          net.ParseIP(address),
		PreferredLifetime: lifetime,
		ValidLifetime:     lifetime,
	})

	return iana
}

func TestLeasedAddressTakesTheAssignedAddress(t *testing.T) {
	address, lifetime, err := leasedAddress(replyWith(assignment("fd00:beef::5", time.Hour)))
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if !address.Equal(net.ParseIP("fd00:beef::5")) {
		t.Errorf("got address %s, want fd00:beef::5", address)
	}

	if lifetime != time.Hour {
		t.Errorf("got lifetime %s, want %s", lifetime, time.Hour)
	}
}

func TestAddressInAdvertisedPrefixTakesTheContainingPrefixLength(t *testing.T) {
	_, metadata, _ := net.ParseCIDR("fd00:6d65:7461::254/128")
	_, other, _ := net.ParseCIDR("fd00:cafe::/64")
	_, prefix, _ := net.ParseCIDR("fd00:beef::/64")

	address, ok := addressInAdvertisedPrefix(net.ParseIP("fd00:beef::5"), []*net.IPNet{metadata, other, prefix})
	if !ok {
		t.Fatal("expected the address to lie in the advertised /64")
	}

	ones, bits := address.Mask.Size()
	if ones != 64 || bits != 128 {
		t.Errorf("got mask /%d of %d bits, want /64 of 128", ones, bits)
	}
}

func TestAddressInAdvertisedPrefixTakesTheLongestContainingPrefix(t *testing.T) {
	_, wide, _ := net.ParseCIDR("fd00::/16")
	_, prefix, _ := net.ParseCIDR("fd00:beef::/64")

	address, ok := addressInAdvertisedPrefix(net.ParseIP("fd00:beef::5"), []*net.IPNet{wide, prefix})
	if !ok {
		t.Fatal("expected the address to lie in the advertised /64")
	}

	ones, _ := address.Mask.Size()
	if ones != 64 {
		t.Errorf("got mask /%d, want /64", ones)
	}
}

func TestAddressInAdvertisedPrefixIgnoresTheDefaultRoute(t *testing.T) {
	_, unspecified, _ := net.ParseCIDR("::/0")

	_, ok := addressInAdvertisedPrefix(net.ParseIP("fd00:beef::5"), []*net.IPNet{unspecified})
	if ok {
		t.Fatal("the default route must never be taken as the lease prefix")
	}
}

func TestAddressInAdvertisedPrefixIgnoresHostRoutes(t *testing.T) {
	_, host, _ := net.ParseCIDR("fd00:beef::5/128")

	_, ok := addressInAdvertisedPrefix(net.ParseIP("fd00:beef::5"), []*net.IPNet{host})
	if ok {
		t.Fatal("a /128 must never be taken as the lease prefix")
	}
}

func TestLeasedAddressFallsBackWhenTheLifetimeIsZero(t *testing.T) {
	_, lifetime, err := leasedAddress(replyWith(assignment("fd00:beef::5", 0)))
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if lifetime != defaultLease6Time {
		t.Errorf("got lifetime %s, want %s", lifetime, defaultLease6Time)
	}
}

func TestLeasedAddressRejectsAReplyWithoutAnAssignment(t *testing.T) {
	_, _, err := leasedAddress(replyWith())
	if err == nil {
		t.Fatal("expected an error for a reply carrying no ia_na")
	}
}

func TestLeasedAddressRejectsAnEmptyAssignment(t *testing.T) {
	_, _, err := leasedAddress(replyWith(&dhcpv6.OptIANA{IaId: [4]byte{1, 2, 3, 4}}))
	if err == nil {
		t.Fatal("expected an error for an ia_na carrying no address")
	}
}
