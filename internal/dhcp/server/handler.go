package server

import (
	agentdhcp "beanstack/api/agent/dhcp"
	"beanstack/internal/shared/logging"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"time"

	"connectrpc.com/connect"
	"github.com/insomniacslk/dhcp/dhcpv4"
)

func (s *Server) buildReply(ctx context.Context, request *dhcpv4.DHCPv4) (*dhcpv4.DHCPv4, error) {
	logger := logging.FromContext(ctx)

	gateway := request.GatewayIPAddr.To4()
	if gateway == nil {
		return nil, nil
	}

	interfaceIndex := binary.BigEndian.Uint32(gateway)
	if interfaceIndex == 0 {
		return nil, nil
	}

	lease, err := s.agent.ResolveLease(ctx, connect.NewRequest(&agentdhcp.ResolveLeaseRequest{
		InterfaceIndex: interfaceIndex,
		MacAddress:     request.ClientHWAddr.String(),
	}))
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			logger.Debugf("ignoring %s from %s on interface %d: no lease here",
				request.MessageType(), request.ClientHWAddr, interfaceIndex)

			return nil, nil
		}

		return nil, fmt.Errorf("resolving lease: %w", err)
	}

	address := net.ParseIP(lease.Msg.GetAddress())
	if address == nil {
		return nil, fmt.Errorf("agent returned an unparsable address %q", lease.Msg.GetAddress())
	}

	serverAddress := net.ParseIP(lease.Msg.GetServerAddress())
	if serverAddress == nil {
		return nil, fmt.Errorf("agent returned an unparsable server address %q", lease.Msg.GetServerAddress())
	}

	switch request.MessageType() {
	case dhcpv4.MessageTypeDiscover:
		logger.Infof("offering %s to %s on interface %d", address, request.ClientHWAddr, interfaceIndex)
		return s.reply(request, dhcpv4.MessageTypeOffer, address, serverAddress, lease.Msg)

	case dhcpv4.MessageTypeRequest:
		wanted := requestedAddress(request)
		if wanted != nil && !wanted.Equal(address) {
			logger.Infof("nak for %s on interface %d: asked for %s, holds %s",
				request.ClientHWAddr, interfaceIndex, wanted, address)

			return s.nak(request, serverAddress)
		}

		logger.Infof("acknowledging %s to %s on interface %d", address, request.ClientHWAddr, interfaceIndex)

		return s.reply(request, dhcpv4.MessageTypeAck, address, serverAddress, lease.Msg)

	default:
		logger.Debugf("ignoring %s from %s on interface %d",
			request.MessageType(), request.ClientHWAddr, interfaceIndex)

		return nil, nil
	}
}

func requestedAddress(request *dhcpv4.DHCPv4) net.IP {
	requested := request.RequestedIPAddress()
	if requested != nil && !requested.IsUnspecified() {
		return requested
	}

	ciaddr := request.ClientIPAddr
	if ciaddr != nil && !ciaddr.IsUnspecified() {
		return ciaddr
	}

	return nil
}

func (s *Server) reply(
	request *dhcpv4.DHCPv4,
	messageType dhcpv4.MessageType,
	address net.IP,
	serverAddress net.IP,
	lease *agentdhcp.ResolveLeaseResponse,
) (*dhcpv4.DHCPv4, error) {
	modifiers := []dhcpv4.Modifier{
		dhcpv4.WithMessageType(messageType),
		dhcpv4.WithYourIP(address),
		dhcpv4.WithOption(dhcpv4.OptSubnetMask(net.CIDRMask(int(lease.GetPrefixLength()), 32))),
		dhcpv4.WithOption(dhcpv4.OptIPAddressLeaseTime(time.Duration(lease.GetLeaseSeconds()) * time.Second)),
		dhcpv4.WithOption(dhcpv4.OptServerIdentifier(serverAddress)),
	}

	router := net.ParseIP(lease.GetRouter())
	if router != nil {
		modifiers = append(modifiers, dhcpv4.WithOption(dhcpv4.OptRouter(router)))
	}

	nameservers := make([]net.IP, 0, len(lease.GetDnsNameservers()))
	for _, nameserver := range lease.GetDnsNameservers() {
		ip := net.ParseIP(nameserver)
		if ip == nil {
			return nil, fmt.Errorf("agent returned an unparsable nameserver %q", nameserver)
		}

		nameservers = append(nameservers, ip)
	}

	if len(nameservers) > 0 {
		modifiers = append(modifiers, dhcpv4.WithOption(dhcpv4.OptDNS(nameservers...)))
	}

	reply, err := dhcpv4.NewReplyFromRequest(request, modifiers...)
	if err != nil {
		return nil, fmt.Errorf("building %s: %w", messageType, err)
	}

	return reply, nil
}

func (s *Server) nak(request *dhcpv4.DHCPv4, serverAddress net.IP) (*dhcpv4.DHCPv4, error) {
	reply, err := dhcpv4.NewReplyFromRequest(request,
		dhcpv4.WithMessageType(dhcpv4.MessageTypeNak),
		dhcpv4.WithOption(dhcpv4.OptServerIdentifier(serverAddress)),
	)
	if err != nil {
		return nil, fmt.Errorf("building nak: %w", err)
	}

	return reply, nil
}
