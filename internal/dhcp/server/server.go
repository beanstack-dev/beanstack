package server

import (
	agentdhcp "beanstack/api/agent/dhcp"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net"

	"github.com/insomniacslk/dhcp/dhcpv4"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const serverPort = 67

const maxPacketSize = 1500

type Server struct {
	agent     agentdhcp.DhcpServiceClient
	agentConn *grpc.ClientConn
	conn      *net.UDPConn
}

func Start(ctx context.Context, agentSocket string, listenAddress net.IP) error {
	conn, err := grpc.NewClient(agentSocket, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating agent grpc client: %w", err)
	}

	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: listenAddress, Port: serverPort})
	if err != nil {
		//goland:noinspection GoUnhandledErrorResult
		conn.Close()
		return fmt.Errorf("listening on %s:%d: %w", listenAddress, serverPort, err)
	}

	s := &Server{
		agent:     agentdhcp.NewDhcpServiceClient(conn),
		agentConn: conn,
		conn:      listener,
	}

	logging.FromContext(ctx).Infof("dhcp responder listening on %s:%d", listenAddress, serverPort)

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
		//goland:noinspection GoUnhandledErrorResult
		s.agentConn.Close()
	}()

	for {
		n, from, err := s.conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}

			logger.Errorf("reading dhcp packet: %s", err)

			continue
		}

		request, err := dhcpv4.FromBytes(buf[:n])
		if err != nil {
			logger.Errorf("parsing dhcp packet: %s", err)
			continue
		}

		reply, err := s.buildReply(ctx, request)
		if err != nil {
			logger.Errorf("building dhcp reply: %s", err)
			continue
		}

		if reply == nil {
			continue
		}

		_, err = s.conn.WriteToUDP(reply.ToBytes(), from)
		if err != nil {
			logger.Errorf("writing dhcp reply: %s", err)
		}
	}
}
