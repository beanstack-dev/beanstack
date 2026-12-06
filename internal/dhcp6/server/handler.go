package server

import (
	agentdhcp "beanstack/api/agent/dhcp"
	"beanstack/internal/shared/logging"
	"context"
	"net"
	"net/netip"
	"time"

	"connectrpc.com/connect"
	"github.com/insomniacslk/dhcp/dhcpv6"
)

func (s *Server) buildReply(ctx context.Context, raw []byte, interfaceIndex uint32, mac net.HardwareAddr) []byte {
	logger := logging.FromContext(ctx)

	incoming, err := dhcpv6.FromBytes(raw)
	if err != nil {
		logger.Debugf("dropping unparsable dhcpv6 packet on interface %d: %v", interfaceIndex, err)
		return nil
	}

	message, err := incoming.GetInnerMessage()
	if err != nil {
		logger.Debugf("dropping dhcpv6 packet with no inner message on interface %d: %v", interfaceIndex, err)
		return nil
	}

	requested := message.Options.ServerID()

	switch message.MessageType {
	case dhcpv6.MessageTypeSolicit, dhcpv6.MessageTypeRebind:
		if requested != nil {
			logger.Debugf("dropping dhcpv6 %s from interface %d carrying a server id", message.MessageType, interfaceIndex)
			return nil
		}

	case dhcpv6.MessageTypeRequest, dhcpv6.MessageTypeRenew:
		if requested == nil || !requested.Equal(s.serverID) {
			logger.Debugf("dropping dhcpv6 %s from interface %d addressed to another server", message.MessageType, interfaceIndex)
			return nil
		}
	}

	lease, err := s.agent.ResolveLease6(ctx, connect.NewRequest(&agentdhcp.ResolveLease6Request{
		InterfaceIndex: interfaceIndex,
		MacAddress:     mac.String(),
	}))
	if err != nil {
		logger.Debugf("no dhcpv6 lease for interface %d: %v", interfaceIndex, err)
		return nil
	}

	address, err := netip.ParseAddr(lease.Msg.GetAddress())
	if err != nil {
		logger.Errorf("agent returned an unparsable address %q: %v", lease.Msg.GetAddress(), err)
		return nil
	}

	lifetime := time.Duration(lease.Msg.GetLeaseSeconds()) * time.Second

	identity := message.Options.OneIANA()
	if identity == nil {
		logger.Debugf("dropping dhcpv6 %s from interface %d with no ia_na", message.MessageType, interfaceIndex)
		return nil
	}

	assignment := &dhcpv6.OptIANA{
		IaId: identity.IaId,
		T1:   lifetime / 2,
		T2:   lifetime * 4 / 5,
	}
	assignment.Options.Add(&dhcpv6.OptIAAddress{
		IPv6Addr:          net.IP(address.AsSlice()),
		PreferredLifetime: lifetime,
		ValidLifetime:     lifetime,
	})

	var reply *dhcpv6.Message

	switch message.MessageType {
	case dhcpv6.MessageTypeSolicit:
		reply, err = dhcpv6.NewAdvertiseFromSolicit(message, dhcpv6.WithServerID(s.serverID), dhcpv6.WithOption(assignment))

	case dhcpv6.MessageTypeRequest, dhcpv6.MessageTypeRenew, dhcpv6.MessageTypeRebind:
		reply, err = dhcpv6.NewReplyFromMessage(message, dhcpv6.WithServerID(s.serverID), dhcpv6.WithOption(assignment))

	default:
		logger.Debugf("ignoring dhcpv6 %s from interface %d", message.MessageType, interfaceIndex)
		return nil
	}

	if err != nil {
		logger.Errorf("building dhcpv6 reply for interface %d: %v", interfaceIndex, err)
		return nil
	}

	return reply.ToBytes()
}
