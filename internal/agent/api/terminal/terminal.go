package terminal

import (
	proto "beanstack/api/agent/terminal"
	"context"
)

//goland:noinspection GoNameStartsWithPackageName
type TerminalServiceServer struct {
	proto.UnimplementedTerminalServiceServer
}

func NewTerminalServiceServer() *TerminalServiceServer {
	return &TerminalServiceServer{}
}

func (s *TerminalServiceServer) NotifyAboutQemuManagerRestart(ctx context.Context, req *proto.TerminalServerStartedRequest) (*proto.TerminalServerStartedResponse, error) {
	// TODO: implement me
	return &proto.TerminalServerStartedResponse{}, nil
}
