package server

import (
	"context"
	"encoding/binary"
	"net"
	"testing"

	"github.com/insomniacslk/dhcp/dhcpv4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedPacket(f *testing.F, messageType dhcpv4.MessageType, modifiers ...dhcpv4.Modifier) {
	f.Helper()

	mac, err := net.ParseMAC("02:aa:bb:cc:dd:ee")
	require.NoError(f, err)

	all := append([]dhcpv4.Modifier{
		dhcpv4.WithMessageType(messageType),
		dhcpv4.WithHwAddr(mac),
		dhcpv4.WithGatewayIP(ifindexIP(7)),
	}, modifiers...)

	packet, err := dhcpv4.New(all...)
	require.NoError(f, err)

	f.Add(packet.ToBytes())
}

func FuzzReplyAnswersOnlyWhatWasAskedAndKeepsTheRelayFields(f *testing.F) {
	seedPacket(f, dhcpv4.MessageTypeDiscover)
	seedPacket(f, dhcpv4.MessageTypeRequest)
	seedPacket(f, dhcpv4.MessageTypeRequest, dhcpv4.WithOption(dhcpv4.OptRequestedIPAddress(net.IPv4(10, 88, 0, 9))))
	seedPacket(f, dhcpv4.MessageTypeRelease)
	seedPacket(f, dhcpv4.MessageTypeDiscover, dhcpv4.WithGatewayIP(net.IPv4zero))
	f.Add([]byte{})

	f.Fuzz(func(t *testing.T, packet []byte) {
		request, err := dhcpv4.FromBytes(packet)
		if err != nil {
			return
		}

		agent := &fakeAgent{response: lease()}

		reply, err := serverFor(agent).buildReply(context.Background(), request)
		require.NoError(t, err)

		gateway := request.GatewayIPAddr.To4()
		if gateway == nil || binary.BigEndian.Uint32(gateway) == 0 {
			assert.Nil(t, reply)
			assert.Zero(t, agent.gotInterfaceIndex)

			return
		}

		assert.Equal(t, binary.BigEndian.Uint32(gateway), agent.gotInterfaceIndex)

		if reply == nil {
			return
		}

		assert.Equal(t, request.TransactionID, reply.TransactionID)
		assert.True(t, request.GatewayIPAddr.Equal(reply.GatewayIPAddr))
		assert.Equal(t, request.ClientHWAddr.String(), reply.ClientHWAddr.String())

		switch reply.MessageType() {
		case dhcpv4.MessageTypeOffer:
			assert.Equal(t, dhcpv4.MessageTypeDiscover, request.MessageType())
			assert.True(t, net.ParseIP(lease().GetAddress()).Equal(reply.YourIPAddr))
		case dhcpv4.MessageTypeAck:
			assert.Equal(t, dhcpv4.MessageTypeRequest, request.MessageType())
			assert.True(t, net.ParseIP(lease().GetAddress()).Equal(reply.YourIPAddr))
		case dhcpv4.MessageTypeNak:
			assert.Equal(t, dhcpv4.MessageTypeRequest, request.MessageType())
		default:
			t.Fatalf("replied with %s to %s", reply.MessageType(), request.MessageType())
		}

		_, err = dhcpv4.FromBytes(reply.ToBytes())
		assert.NoError(t, err)
	})
}
