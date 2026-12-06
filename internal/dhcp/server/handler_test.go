package server

import (
	agentdhcp "beanstack/api/agent/dhcp"
	"beanstack/internal/shared/logging"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"testing"

	"connectrpc.com/connect"
	"github.com/insomniacslk/dhcp/dhcpv4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	logging.Init(false)
	os.Exit(m.Run())
}

type fakeAgent struct {
	response *agentdhcp.ResolveLeaseResponse
	err      error

	gotInterfaceIndex uint32
	gotMacAddress     string
}

func (f *fakeAgent) ResolveLease(_ context.Context, in *connect.Request[agentdhcp.ResolveLeaseRequest]) (*connect.Response[agentdhcp.ResolveLeaseResponse], error) {
	f.gotInterfaceIndex = in.Msg.GetInterfaceIndex()
	f.gotMacAddress = in.Msg.GetMacAddress()

	if f.err != nil {
		return nil, f.err
	}

	return connect.NewResponse(f.response), nil
}

func (f *fakeAgent) ResolveLease6(_ context.Context, _ *connect.Request[agentdhcp.ResolveLease6Request]) (*connect.Response[agentdhcp.ResolveLease6Response], error) {
	return nil, fmt.Errorf("the v4 responder never resolves a v6 lease")
}

func (f *fakeAgent) ResolveRouter6(_ context.Context, _ *connect.Request[agentdhcp.ResolveRouter6Request]) (*connect.Response[agentdhcp.ResolveRouter6Response], error) {
	return nil, fmt.Errorf("the v4 responder never resolves a v6 router")
}

func (f *fakeAgent) ListRouters6(_ context.Context, _ *connect.Request[agentdhcp.ListRouters6Request]) (*connect.Response[agentdhcp.ListRouters6Response], error) {
	return nil, fmt.Errorf("the v4 responder never lists v6 routers")
}

func lease() *agentdhcp.ResolveLeaseResponse {
	return &agentdhcp.ResolveLeaseResponse{
		Address:       "10.88.0.5",
		PrefixLength:  24,
		Router:        "10.88.0.1",
		ServerAddress: "10.88.0.1",
		LeaseSeconds:  3600,
	}
}

func request(t *testing.T, messageType dhcpv4.MessageType, giaddr net.IP, modifiers ...dhcpv4.Modifier) *dhcpv4.DHCPv4 {
	t.Helper()

	mac, err := net.ParseMAC("02:aa:bb:cc:dd:ee")
	require.NoError(t, err)

	all := append([]dhcpv4.Modifier{
		dhcpv4.WithMessageType(messageType),
		dhcpv4.WithHwAddr(mac),
		dhcpv4.WithGatewayIP(giaddr),
	}, modifiers...)

	packet, err := dhcpv4.New(all...)
	require.NoError(t, err)

	return packet
}

func ifindexIP(index uint32) net.IP {
	return net.IPv4(byte(index>>24), byte(index>>16), byte(index>>8), byte(index)) //nolint:gosec // Splits a 32-bit index into its bytes.
}

func serverFor(agent *fakeAgent) *Server {
	return &Server{agent: agent}
}

func TestDiscoverIsOfferedTheResolvedLease(t *testing.T) {
	t.Parallel()

	// arrange
	s := serverFor(&fakeAgent{response: lease()})

	// act
	reply, err := s.buildReply(context.Background(), request(t, dhcpv4.MessageTypeDiscover, ifindexIP(173)))

	// assert
	require.NoError(t, err)
	require.NotNil(t, reply, "expected an offer, got silence")

	assert.Equal(t, dhcpv4.MessageTypeOffer, reply.MessageType())
	assert.Equal(t, "10.88.0.5", reply.YourIPAddr.String())
	assert.Equal(t, "ffffff00", reply.SubnetMask().String())
	assert.Equal(t, []net.IP{net.ParseIP("10.88.0.1").To4()}, reply.Router())
	assert.Equal(t, "10.88.0.1", reply.ServerIdentifier().String())
	assert.EqualValues(t, 3600, reply.IPAddressLeaseTime(0).Seconds())
}

func TestLeaseNameserversRideOptionSix(t *testing.T) {
	t.Parallel()

	// arrange
	withDNS := lease()
	withDNS.DnsNameservers = []string{"1.1.1.1", "9.9.9.9"}
	s := serverFor(&fakeAgent{response: withDNS})

	// act
	reply, err := s.buildReply(context.Background(), request(t, dhcpv4.MessageTypeDiscover, ifindexIP(173)))

	// assert
	require.NoError(t, err)
	require.NotNil(t, reply)
	assert.Equal(t, []net.IP{net.ParseIP("1.1.1.1").To4(), net.ParseIP("9.9.9.9").To4()}, reply.DNS())
}

func TestLeaseWithoutNameserversCarriesNoOptionSix(t *testing.T) {
	t.Parallel()

	// arrange
	s := serverFor(&fakeAgent{response: lease()})

	// act
	reply, err := s.buildReply(context.Background(), request(t, dhcpv4.MessageTypeDiscover, ifindexIP(173)))

	// assert
	require.NoError(t, err)
	require.NotNil(t, reply)
	assert.Empty(t, reply.DNS())
}

func TestUnparsableNameserverIsAnError(t *testing.T) {
	t.Parallel()

	// arrange
	withDNS := lease()
	withDNS.DnsNameservers = []string{"not-an-ip"}
	s := serverFor(&fakeAgent{response: withDNS})

	// act
	_, err := s.buildReply(context.Background(), request(t, dhcpv4.MessageTypeDiscover, ifindexIP(173)))

	// assert
	require.Error(t, err)
}

func TestIdentityComesFromGiaddrAndChaddr(t *testing.T) {
	t.Parallel()

	// arrange
	agent := &fakeAgent{response: lease()}
	s := serverFor(agent)

	// act
	_, err := s.buildReply(context.Background(), request(t, dhcpv4.MessageTypeDiscover, ifindexIP(4242)))

	// assert
	require.NoError(t, err)
	assert.EqualValues(t, 4242, agent.gotInterfaceIndex)
	assert.Equal(t, "02:aa:bb:cc:dd:ee", agent.gotMacAddress)
}

func TestReplyKeepsGiaddrSoTheRelayCanDeliverIt(t *testing.T) {
	t.Parallel()

	for _, messageType := range []dhcpv4.MessageType{dhcpv4.MessageTypeDiscover, dhcpv4.MessageTypeRequest} {
		t.Run(messageType.String(), func(t *testing.T) {
			t.Parallel()

			// arrange
			s := serverFor(&fakeAgent{response: lease()})

			// act
			reply, err := s.buildReply(context.Background(), request(t, messageType, ifindexIP(173)))

			// assert
			require.NoError(t, err)
			require.NotNil(t, reply)
			assert.Equal(t, "0.0.0.173", reply.GatewayIPAddr.String())
		})
	}
}

func TestRequestForTheHeldAddressIsAcked(t *testing.T) {
	t.Parallel()

	// arrange
	s := serverFor(&fakeAgent{response: lease()})
	req := request(t, dhcpv4.MessageTypeRequest, ifindexIP(173),
		dhcpv4.WithOption(dhcpv4.OptRequestedIPAddress(net.ParseIP("10.88.0.5"))))

	// act
	reply, err := s.buildReply(context.Background(), req)

	// assert
	require.NoError(t, err)
	require.NotNil(t, reply)
	assert.Equal(t, dhcpv4.MessageTypeAck, reply.MessageType())
}

func TestRequestForAnotherAddressIsNaked(t *testing.T) {
	t.Parallel()

	// arrange
	s := serverFor(&fakeAgent{response: lease()})
	req := request(t, dhcpv4.MessageTypeRequest, ifindexIP(173),
		dhcpv4.WithOption(dhcpv4.OptRequestedIPAddress(net.ParseIP("10.88.0.99"))))

	// act
	reply, err := s.buildReply(context.Background(), req)

	// assert
	require.NoError(t, err)
	require.NotNil(t, reply)
	assert.Equal(t, dhcpv4.MessageTypeNak, reply.MessageType())
}

func TestRenewalCarriesTheAddressInCiaddr(t *testing.T) {
	t.Parallel()

	// arrange
	s := serverFor(&fakeAgent{response: lease()})
	req := request(t, dhcpv4.MessageTypeRequest, ifindexIP(173),
		dhcpv4.WithClientIP(net.ParseIP("10.88.0.5")))

	// act
	reply, err := s.buildReply(context.Background(), req)

	// assert
	require.NoError(t, err)
	require.NotNil(t, reply)
	assert.Equal(t, dhcpv4.MessageTypeAck, reply.MessageType())
}

func TestUnknownAdapterIsAnsweredWithSilence(t *testing.T) {
	t.Parallel()

	// arrange
	s := serverFor(&fakeAgent{err: connect.NewError(connect.CodeNotFound, errors.New("no lease for this adapter"))})

	// act
	reply, err := s.buildReply(context.Background(), request(t, dhcpv4.MessageTypeDiscover, ifindexIP(173)))

	// assert
	require.NoError(t, err)
	assert.Nil(t, reply)
}

func TestUnrelayedPacketIsIgnored(t *testing.T) {
	t.Parallel()

	// arrange
	s := serverFor(&fakeAgent{response: lease()})

	// act
	reply, err := s.buildReply(context.Background(), request(t, dhcpv4.MessageTypeDiscover, net.IPv4zero))

	// assert
	require.NoError(t, err)
	assert.Nil(t, reply)
}

func TestNetworkWithoutGatewayOffersNoRouter(t *testing.T) {
	t.Parallel()

	// arrange
	response := lease()
	response.Router = ""
	s := serverFor(&fakeAgent{response: response})

	// act
	reply, err := s.buildReply(context.Background(), request(t, dhcpv4.MessageTypeDiscover, ifindexIP(173)))

	// assert
	require.NoError(t, err)
	require.NotNil(t, reply)
	assert.Empty(t, reply.Router())
}
