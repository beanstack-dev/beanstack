package client

import (
	"beanstack/api/clientretry"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"net/http"

	"connectrpc.com/connect"
)

type Client struct {
	httpClient *http.Client
	transport  *http.Transport
	baseURL    string
	options    connect.ClientOption
}

func NewBeanstackClient(endpoint string) (*Client, error) {
	var protocols http.Protocols
	protocols.SetUnencryptedHTTP2(true)

	transport := &http.Transport{Protocols: &protocols}

	return &Client{
		httpClient: &http.Client{Transport: transport},
		transport:  transport,
		baseURL:    "http://" + endpoint,
		options:    connect.WithInterceptors(clientretry.AbortedConnectInterceptor()),
	}, nil
}

func (b *Client) Close() error {
	b.transport.CloseIdleConnections()

	return nil
}

func (b *Client) ImagesService() northboundconnect.ImagesServiceClient {
	return northboundconnect.NewImagesServiceClient(b.httpClient, b.baseURL, b.options)
}

func (b *Client) InstanceService() northboundconnect.InstanceServiceClient {
	return northboundconnect.NewInstanceServiceClient(b.httpClient, b.baseURL, b.options)
}

func (b *Client) NetworkService() northboundconnect.NetworkServiceClient {
	return northboundconnect.NewNetworkServiceClient(b.httpClient, b.baseURL, b.options)
}

func (b *Client) PoolService() northboundconnect.PoolServiceClient {
	return northboundconnect.NewPoolServiceClient(b.httpClient, b.baseURL, b.options)
}

func (b *Client) VipService() northboundconnect.VipServiceClient {
	return northboundconnect.NewVipServiceClient(b.httpClient, b.baseURL, b.options)
}

func (b *Client) VolumeService() northboundconnect.VolumeServiceClient {
	return northboundconnect.NewVolumeServiceClient(b.httpClient, b.baseURL, b.options)
}
