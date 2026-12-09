package server

import (
	agentdhcp "beanstack/api/agent/dhcp"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net"
	"os"
	"testing"

	"connectrpc.com/connect"
	"github.com/insomniacslk/dhcp/dhcpv6"
	"github.com/insomniacslk/dhcp/iana"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const leasedAddress = "fd00:88::5"

func TestMain(m *testing.M) {
	logging.Init(false)
	os.Exit(m.Run())
}

type fakeAgent struct{}

func (fakeAgent) ResolveLease(_ context.Context, _ *connect.Request[agentdhcp.ResolveLeaseRequest]) (*connect.Response[agentdhcp.ResolveLeaseResponse], error) {
	return nil, fmt.Errorf("the v6 responder never resolves a v4 lease")
}

func (fakeAgent) ResolveLease6(_ context.Context, _ *connect.Request[agentdhcp.ResolveLease6Request]) (*connect.Response[agentdhcp.ResolveLease6Response], error) {
	return connect.NewResponse(&agentdhcp.ResolveLease6Response{Address: leasedAddress, LeaseSeconds: 3600}), nil
}

func (fakeAgent) ResolveRouter6(_ context.Context, _ *connect.Request[agentdhcp.ResolveRouter6Request]) (*connect.Response[agentdhcp.ResolveRouter6Response], error) {
	return nil, fmt.Errorf("the v6 responder never resolves a router")
}

func (fakeAgent) ListRouters6(_ context.Context, _ *connect.Request[agentdhcp.ListRouters6Request]) (*connect.Response[agentdhcp.ListRouters6Response], error) {
	return nil, fmt.Errorf("the v6 responder never lists routers")
}

func fuzzServer(f *testing.F) *Server {
	f.Helper()

	mac, err := net.ParseMAC("02:00:00:00:00:01")
	require.NoError(f, err)

	return &Server{agent: fakeAgent{}, serverID: &dhcpv6.DUIDLL{HWType: iana.HWTypeEthernet, LinkLayerAddr: mac}}
}

func seedMessage(f *testing.F, messageType dhcpv6.MessageType, serverID dhcpv6.DUID) {
	f.Helper()

	mac, err := net.ParseMAC("02:aa:bb:cc:dd:ee")
	require.NoError(f, err)

	message, err := dhcpv6.NewSolicit(mac)
	require.NoError(f, err)

	message.MessageType = messageType
	if serverID != nil {
		message.AddOption(dhcpv6.OptServerID(serverID))
	}

	f.Add(message.ToBytes())

	relayed, err := dhcpv6.EncapsulateRelay(message, dhcpv6.MessageTypeRelayForward, net.IPv6loopback, net.IPv6loopback)
	require.NoError(f, err)

	f.Add(relayed.ToBytes())
}

func FuzzReplyAnswersOnlyWhatWasAskedWithTheLeaseAndOurServerID(f *testing.F) {
	server := fuzzServer(f)

	seedMessage(f, dhcpv6.MessageTypeSolicit, nil)
	seedMessage(f, dhcpv6.MessageTypeRequest, server.serverID)
	seedMessage(f, dhcpv6.MessageTypeRenew, server.serverID)
	seedMessage(f, dhcpv6.MessageTypeRebind, nil)
	seedMessage(f, dhcpv6.MessageTypeRequest, &dhcpv6.DUIDEN{EnterpriseNumber: 1})
	seedMessage(f, dhcpv6.MessageTypeRelease, server.serverID)
	f.Add([]byte{})

	f.Fuzz(func(t *testing.T, packet []byte) {
		raw := server.buildReply(context.Background(), packet, 7, net.HardwareAddr{2, 0xaa, 0xbb, 0xcc, 0xdd, 0xee})
		if raw == nil {
			return
		}

		incoming, err := dhcpv6.FromBytes(packet)
		require.NoError(t, err)

		request, err := incoming.GetInnerMessage()
		require.NoError(t, err)

		decoded, err := dhcpv6.FromBytes(raw)
		require.NoError(t, err)

		reply, ok := decoded.(*dhcpv6.Message)
		require.True(t, ok, "replied with a %T", decoded)

		switch request.MessageType {
		case dhcpv6.MessageTypeSolicit:
			assert.Equal(t, dhcpv6.MessageTypeAdvertise, reply.MessageType)
			assert.Nil(t, request.Options.ServerID())
		case dhcpv6.MessageTypeRebind:
			assert.Equal(t, dhcpv6.MessageTypeReply, reply.MessageType)
			assert.Nil(t, request.Options.ServerID())
		case dhcpv6.MessageTypeRequest, dhcpv6.MessageTypeRenew:
			assert.Equal(t, dhcpv6.MessageTypeReply, reply.MessageType)
			assert.True(t, server.serverID.Equal(request.Options.ServerID()))
		default:
			t.Fatalf("replied with %s to %s", reply.MessageType, request.MessageType)
		}

		assert.Equal(t, request.TransactionID, reply.TransactionID)
		assert.True(t, server.serverID.Equal(reply.Options.ServerID()))

		assignment := reply.Options.OneIANA()
		require.NotNil(t, assignment)
		assert.Equal(t, request.Options.OneIANA().IaId, assignment.IaId)

		address := assignment.Options.OneAddress()
		require.NotNil(t, address)
		assert.True(t, net.ParseIP(leasedAddress).Equal(address.IPv6Addr))
	})
}
