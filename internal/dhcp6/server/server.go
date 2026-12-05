package server

import (
	agentdhcp "beanstack/api/agent/dhcp"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/stamp"
	"context"
	"fmt"
	"net"

	"github.com/insomniacslk/dhcp/dhcpv6"
	"github.com/insomniacslk/dhcp/iana"
	"golang.org/x/net/ipv6"
	"golang.org/x/sys/unix"
)

const serverPort = 547

const maxPacketSize = 1500

type Server struct {
	agent       agentdhcp.DhcpServiceClient
	conn        *ipv6.PacketConn
	baseAddress net.IP
	serverID    dhcpv6.DUID
}

func Start(ctx context.Context, agent agentdhcp.DhcpServiceClient, metadataBaseAddress net.IP, serverMac net.HardwareAddr) error {
	listener, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6unspecified, Port: serverPort})
	if err != nil {
		return fmt.Errorf("listening on [::]:%d: %w", serverPort, err)
	}

	rawConn, err := listener.SyscallConn()
	if err != nil {
		return fmt.Errorf("getting raw connection: %w", err)
	}

	var sockoptErr error

	err = rawConn.Control(func(fd uintptr) {
		sockoptErr = unix.SetsockoptInt(int(fd), unix.SOL_IPV6, unix.IPV6_FREEBIND, 1)
	})
	if err == nil {
		err = sockoptErr
	}

	if err != nil {
		return fmt.Errorf("enabling freebind: %w", err)
	}

	packetConn := ipv6.NewPacketConn(listener)

	err = packetConn.SetControlMessage(ipv6.FlagDst, true)
	if err != nil {
		return fmt.Errorf("requesting destination addresses: %w", err)
	}

	s := &Server{
		agent:       agent,
		conn:        packetConn,
		baseAddress: metadataBaseAddress.To16(),
		serverID: &dhcpv6.DUIDLL{
			HWType:        iana.HWTypeEthernet,
			LinkLayerAddr: serverMac,
		},
	}

	logging.FromContext(ctx).Infof("dhcpv6 responder listening on [::]:%d", serverPort)

	go s.serve(ctx)

	return nil
}

func (s *Server) serve(ctx context.Context) {
	logger := logging.FromContext(ctx)
	buf := make([]byte, maxPacketSize)

	go func() {
		<-ctx.Done()
		//goland:noinspection GoUnhandledErrorResult
		s.conn.Close()
	}()

	for {
		n, cm, from, err := s.conn.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}

			logger.Errorf("reading packet: %v", err)

			continue
		}

		if cm == nil || cm.Dst == nil {
			logger.Debugf("dropping packet from %s without a destination address", from)
			continue
		}

		mac, interfaceIndex, stamped := stamp.Decode(s.baseAddress, cm.Dst)
		if !stamped {
			logger.Debugf("dropping packet from %s to unstamped address %s", from, cm.Dst)
			continue
		}

		reply := s.buildReply(ctx, buf[:n], interfaceIndex, mac)
		if reply == nil {
			continue
		}

		_, err = s.conn.WriteTo(reply, &ipv6.ControlMessage{Src: cm.Dst}, from)
		if err != nil {
			logger.Errorf("sending reply to %s: %v", from, err)
		}
	}
}
