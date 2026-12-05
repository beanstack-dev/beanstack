package dhcpclient

import (
	"net"
	"testing"
	"time"

	"github.com/insomniacslk/dhcp/dhcpv6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	t.Parallel()

	// act
	address, lifetime, err := leasedAddress(replyWith(assignment("fd00:beef::5", time.Hour)))

	// assert
	require.NoError(t, err)
	assert.True(t, address.Equal(net.ParseIP("fd00:beef::5")), "got address %s, want fd00:beef::5", address)
	assert.Equal(t, time.Hour, lifetime)
}

func TestAddressInAdvertisedPrefixTakesTheContainingPrefixLength(t *testing.T) {
	t.Parallel()

	// arrange
	_, metadata, _ := net.ParseCIDR("fd00:6d65:7461::254/128")
	_, other, _ := net.ParseCIDR("fd00:cafe::/64")
	_, prefix, _ := net.ParseCIDR("fd00:beef::/64")

	// act
	address, ok := addressInAdvertisedPrefix(net.ParseIP("fd00:beef::5"), []*net.IPNet{metadata, other, prefix})

	// assert
	require.True(t, ok, "expected the address to lie in the advertised /64")

	ones, bits := address.Mask.Size()
	assert.Equal(t, 64, ones)
	assert.Equal(t, 128, bits)
}

func TestAddressInAdvertisedPrefixTakesTheLongestContainingPrefix(t *testing.T) {
	t.Parallel()

	// arrange
	_, wide, _ := net.ParseCIDR("fd00::/16")
	_, prefix, _ := net.ParseCIDR("fd00:beef::/64")

	// act
	address, ok := addressInAdvertisedPrefix(net.ParseIP("fd00:beef::5"), []*net.IPNet{wide, prefix})

	// assert
	require.True(t, ok, "expected the address to lie in the advertised /64")

	ones, _ := address.Mask.Size()
	assert.Equal(t, 64, ones)
}

func TestAddressInAdvertisedPrefixIgnoresTheDefaultRoute(t *testing.T) {
	t.Parallel()

	// arrange
	_, unspecified, _ := net.ParseCIDR("::/0")

	// act
	_, ok := addressInAdvertisedPrefix(net.ParseIP("fd00:beef::5"), []*net.IPNet{unspecified})

	// assert
	assert.False(t, ok, "the default route must never be taken as the lease prefix")
}

func TestAddressInAdvertisedPrefixIgnoresHostRoutes(t *testing.T) {
	t.Parallel()

	// arrange
	_, host, _ := net.ParseCIDR("fd00:beef::5/128")

	// act
	_, ok := addressInAdvertisedPrefix(net.ParseIP("fd00:beef::5"), []*net.IPNet{host})

	// assert
	assert.False(t, ok, "a /128 must never be taken as the lease prefix")
}

func TestLeasedAddressFallsBackWhenTheLifetimeIsZero(t *testing.T) {
	t.Parallel()

	// act
	_, lifetime, err := leasedAddress(replyWith(assignment("fd00:beef::5", 0)))

	// assert
	require.NoError(t, err)
	assert.Equal(t, defaultLease6Time, lifetime)
}

func TestLeasedAddressRejectsAReplyWithoutAnAssignment(t *testing.T) {
	t.Parallel()

	// act
	_, _, err := leasedAddress(replyWith())

	// assert
	assert.Error(t, err, "expected an error for a reply carrying no ia_na")
}

func TestLeasedAddressRejectsAnEmptyAssignment(t *testing.T) {
	t.Parallel()

	// act
	_, _, err := leasedAddress(replyWith(&dhcpv6.OptIANA{IaId: [4]byte{1, 2, 3, 4}}))

	// assert
	assert.Error(t, err, "expected an error for an ia_na carrying no address")
}
