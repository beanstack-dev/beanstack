package client

import (
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type BeanstackClient struct {
	Conn *grpc.ClientConn
}

func NewBeanstackClient(endpoint string) (*BeanstackClient, error) {
	conn, err := grpc.NewClient(endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return &BeanstackClient{
		Conn: conn,
	}, nil
}

func (b *BeanstackClient) Close() error {
	err := b.Conn.Close()
	if err != nil {
		return fmt.Errorf("closing grpc client: %w", err)
	}
	return nil
}
