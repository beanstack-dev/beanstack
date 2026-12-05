package server

import (
	agentdns "beanstack/api/agent/dns"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/stamp"
	"context"
	"fmt"
	"net"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"golang.org/x/net/ipv6"
	"golang.org/x/sys/unix"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const serverPort = 53

const maxPacketSize = 4096

type Server struct {
	agent       agentdns.DnsServiceClient
	conn        *ipv6.PacketConn
	baseAddress net.IP
}

func Start(ctx context.Context, agentSocket string, metadataBaseAddress net.IP) error {
	conn, err := grpc.NewClient(agentSocket, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating agent grpc client: %w", err)
	}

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
		agent:       agentdns.NewDnsServiceClient(conn),
		conn:        packetConn,
		baseAddress: metadataBaseAddress.To16(),
	}

	logging.FromContext(ctx).Infof("dns responder listening on [::]:%d", serverPort)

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

		_, interfaceIndex, stamped := stamp.Decode(s.baseAddress, cm.Dst)
		if !stamped {
			logger.Debugf("dropping packet from %s to unstamped address %s", from, cm.Dst)
			continue
		}

		reply := s.buildReply(ctx, buf[:n], interfaceIndex)
		if reply == nil {
			continue
		}

		_, err = s.conn.WriteTo(reply, &ipv6.ControlMessage{Src: cm.Dst}, from)
		if err != nil {
			logger.Errorf("sending reply to %s: %v", from, err)
		}
	}
}
