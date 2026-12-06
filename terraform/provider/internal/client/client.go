package client

import (
	"beanstack/api/clientretry"
	"beanstack/api/controlplane/northbound"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Client struct {
	Conn *grpc.ClientConn
}

func NewBeanstackClient(endpoint string) (*Client, error) {
	conn, err := grpc.NewClient(
		endpoint,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(clientretry.AbortedInterceptor()),
	)
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return &Client{
		Conn: conn,
	}, nil
}

func (b *Client) Close() error {
	err := b.Conn.Close()
	if err != nil {
		return fmt.Errorf("closing grpc client: %w", err)
	}

	return nil
}

func (b *Client) ImagesService() northbound.ImagesServiceClient {
	return northbound.NewImagesServiceClient(b.Conn)
}

func (b *Client) InstanceService() northbound.InstanceServiceClient {
	return northbound.NewInstanceServiceClient(b.Conn)
}

func (b *Client) NetworkService() northbound.NetworkServiceClient {
	return northbound.NewNetworkServiceClient(b.Conn)
}

func (b *Client) PoolService() northbound.PoolServiceClient {
	return northbound.NewPoolServiceClient(b.Conn)
}

func (b *Client) VipService() northbound.VipServiceClient {
	return northbound.NewVipServiceClient(b.Conn)
}

func (b *Client) VolumeService() northbound.VolumeServiceClient {
	return northbound.NewVolumeServiceClient(b.Conn)
}
