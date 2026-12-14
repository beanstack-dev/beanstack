package server

import (
	agentdns "beanstack/api/agent/dns"
	"beanstack/internal/shared/logging"
	"context"
	"errors"
	"net"
	"os"
	"testing"

	"connectrpc.com/connect"
	"github.com/miekg/dns"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	logging.Init(false)
	os.Exit(m.Run())
}

type fakeAgent struct {
	response *agentdns.ResolveNameResponse
	err      error

	called            bool
	gotInterfaceIndex uint32
	gotInstanceName   string
	gotNetworkName    string
}

func (f *fakeAgent) ResolveName(_ context.Context, in *connect.Request[agentdns.ResolveNameRequest]) (*connect.Response[agentdns.ResolveNameResponse], error) {
	f.called = true
	f.gotInterfaceIndex = in.Msg.GetInterfaceIndex()
	f.gotInstanceName = in.Msg.GetInstanceName()
	f.gotNetworkName = in.Msg.GetNetworkName()

	if f.err != nil {
		return nil, f.err
	}

	return connect.NewResponse(f.response), nil
}

func serverFor(agent *fakeAgent) *Server {
	return &Server{agent: agent}
}

func query(t *testing.T, name string, qtype uint16) []byte {
	t.Helper()

	msg := new(dns.Msg)
	msg.SetQuestion(name, qtype)

	raw, err := msg.Pack()
	require.NoError(t, err)

	return raw
}

func unpack(t *testing.T, raw []byte) *dns.Msg {
	t.Helper()
	require.NotNil(t, raw, "expected a reply, got silence")

	msg := new(dns.Msg)
	require.NoError(t, msg.Unpack(raw))

	return msg
}

func TestBareNameResolvesToAnARecord(t *testing.T) {
	t.Parallel()

	// arrange
	agent := &fakeAgent{response: &agentdns.ResolveNameResponse{
		Addresses: []*agentdns.ResolvedName{{Address: "10.88.0.5", NetworkName: "net1"}},
	}}
	s := serverFor(agent)

	// act
	reply := unpack(t, s.buildReply(context.Background(), query(t, "web1.", dns.TypeA), 173))

	// assert
	assert.EqualValues(t, 173, agent.gotInterfaceIndex)
	assert.Equal(t, "web1", agent.gotInstanceName)
	assert.Equal(t, "", agent.gotNetworkName)

	assert.Equal(t, dns.RcodeSuccess, reply.Rcode)
	assert.True(t, reply.Authoritative)
	assert.False(t, reply.RecursionAvailable)
	require.Len(t, reply.Answer, 1)

	record, ok := reply.Answer[0].(*dns.A)
	require.True(t, ok)
	assert.Equal(t, net.ParseIP("10.88.0.5").To4(), record.A)
	assert.Equal(t, "web1.", record.Hdr.Name)
}

func TestInternalSuffixAndCaseAreNormalized(t *testing.T) {
	t.Parallel()

	// arrange
	agent := &fakeAgent{response: &agentdns.ResolveNameResponse{
		Addresses: []*agentdns.ResolvedName{{Address: "10.88.0.5"}},
	}}
	s := serverFor(agent)

	// act
	reply := unpack(t, s.buildReply(context.Background(), query(t, "WEB1.Internal.", dns.TypeA), 173))

	// assert
	assert.Equal(t, "web1", agent.gotInstanceName)
	assert.Equal(t, "", agent.gotNetworkName)
	assert.Equal(t, dns.RcodeSuccess, reply.Rcode)
	require.Len(t, reply.Answer, 1)
}

func TestNetworkQualifiedNameCarriesTheNetwork(t *testing.T) {
	t.Parallel()

	// arrange
	agent := &fakeAgent{response: &agentdns.ResolveNameResponse{
		Addresses: []*agentdns.ResolvedName{{Address: "10.88.0.5", NetworkName: "net1"}},
	}}
	s := serverFor(agent)

	// act
	_ = unpack(t, s.buildReply(context.Background(), query(t, "web1.net1.internal.", dns.TypeA), 173))

	// assert
	assert.Equal(t, "web1", agent.gotInstanceName)
	assert.Equal(t, "net1", agent.gotNetworkName)
}

func TestUnknownNameIsNxdomain(t *testing.T) {
	t.Parallel()

	// arrange
	agent := &fakeAgent{err: connect.NewError(connect.CodeNotFound, errors.New("no instance with this name"))}
	s := serverFor(agent)

	// act
	reply := unpack(t, s.buildReply(context.Background(), query(t, "ghost.internal.", dns.TypeA), 173))

	// assert
	assert.Equal(t, dns.RcodeNameError, reply.Rcode)
	assert.Empty(t, reply.Answer)
}

func TestForeignZoneIsRefusedWithoutResolving(t *testing.T) {
	t.Parallel()

	// arrange
	agent := &fakeAgent{}
	s := serverFor(agent)

	// act
	reply := unpack(t, s.buildReply(context.Background(), query(t, "google.com.", dns.TypeA), 173))

	// assert
	assert.Equal(t, dns.RcodeRefused, reply.Rcode)
	assert.False(t, agent.called)
}

func TestAaaaForAnIpv4OnlyNameIsEmptyNoerror(t *testing.T) {
	t.Parallel()

	// arrange
	agent := &fakeAgent{response: &agentdns.ResolveNameResponse{
		Addresses: []*agentdns.ResolvedName{{Address: "10.88.0.5"}},
	}}
	s := serverFor(agent)

	// act
	reply := unpack(t, s.buildReply(context.Background(), query(t, "web1.internal.", dns.TypeAAAA), 173))

	// assert
	assert.Equal(t, dns.RcodeSuccess, reply.Rcode)
	assert.Empty(t, reply.Answer)
}

func TestAgentFailureIsServfail(t *testing.T) {
	t.Parallel()

	// arrange
	agent := &fakeAgent{err: connect.NewError(connect.CodeUnavailable, errors.New("control plane unreachable"))}
	s := serverFor(agent)

	// act
	reply := unpack(t, s.buildReply(context.Background(), query(t, "web1.internal.", dns.TypeA), 173))

	// assert
	assert.Equal(t, dns.RcodeServerFailure, reply.Rcode)
}
