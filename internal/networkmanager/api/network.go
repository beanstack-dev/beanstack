package api

import (
	"beanstack/api/networkmanager"
)

type NetworkServiceServer struct {
	networkmanager.UnimplementedNetworkServiceServer
}

func NewNetworkServiceServer() *NetworkServiceServer {
	return &NetworkServiceServer{}
}
