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
	address, lifetime, err := leasedAddress(replyWith(assignment("fd00:beef::5", time.Hour)), 64)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if !address.IP.Equal(net.ParseIP("fd00:beef::5")) {
		t.Errorf("got address %s, want fd00:beef::5", address.IP)
	}

	if lifetime != time.Hour {
		t.Errorf("got lifetime %s, want %s", lifetime, time.Hour)
	}
}

// dhcpv6 says nothing about the prefix, so the lease takes the advertised
// on-link length: at /128 it would collide with the same address configured
// on-link by cloud-init.
func TestLeasedAddressTakesTheAdvertisedPrefixLength(t *testing.T) {
	address, _, err := leasedAddress(replyWith(assignment("fd00:beef::5", time.Hour)), 64)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ones, bits := address.Mask.Size()
	if ones != 64 || bits != 128 {
		t.Errorf("got mask /%d of %d bits, want /64 of 128", ones, bits)
	}
}

func TestLeasedAddressFallsBackWhenTheLifetimeIsZero(t *testing.T) {
	_, lifetime, err := leasedAddress(replyWith(assignment("fd00:beef::5", 0)), 64)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if lifetime != defaultLease6Time {
		t.Errorf("got lifetime %s, want %s", lifetime, defaultLease6Time)
	}
}

func TestLeasedAddressRejectsAReplyWithoutAnAssignment(t *testing.T) {
	_, _, err := leasedAddress(replyWith(), 64)
	if err == nil {
		t.Fatal("expected an error for a reply carrying no ia_na")
	}
}

func TestLeasedAddressRejectsAnEmptyAssignment(t *testing.T) {
	_, _, err := leasedAddress(replyWith(&dhcpv6.OptIANA{IaId: [4]byte{1, 2, 3, 4}}), 64)
	if err == nil {
		t.Fatal("expected an error for an ia_na carrying no address")
	}
}
