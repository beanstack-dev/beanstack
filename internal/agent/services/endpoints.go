package services

import (
	"beanstack/api/containermanager/containermanagerconnect"
	"beanstack/api/microvmmanager/microvmmanagerconnect"
	"beanstack/api/networkmanager/networkmanagerconnect"
	"beanstack/api/qemumanager/qemumanagerconnect"
	"beanstack/api/storagemanager/storagemanagerconnect"
	"beanstack/api/volumeservice/volumeserviceconnect"
	"beanstack/internal/utils/network"
	"fmt"
)

type Endpoints struct {
	ContainerManagerAPI string
	MicroVMManagerAPI   string
	QemuManagerAPI      string
	NetworkManagerAPI   string
	StorageManagerAPI   string
	VolumeServiceAPI    string
}

func (e Endpoints) ContainerManager() (containermanagerconnect.ContainerServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(e.ContainerManagerAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating client: %w", err)
	}

	return containermanagerconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}

func (e Endpoints) MicroVMManager() (microvmmanagerconnect.MicroVmServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(e.MicroVMManagerAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating client: %w", err)
	}

	return microvmmanagerconnect.NewMicroVmServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}

func (e Endpoints) QemuManager() (qemumanagerconnect.QemuServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(e.QemuManagerAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating client: %w", err)
	}

	return qemumanagerconnect.NewQemuServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}

func (e Endpoints) NetworkManager() (networkmanagerconnect.NetworkServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(e.NetworkManagerAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating client: %w", err)
	}

	return networkmanagerconnect.NewNetworkServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}

func (e Endpoints) StorageManager() (storagemanagerconnect.StorageServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(e.StorageManagerAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating storage manager client: %w", err)
	}

	return storagemanagerconnect.NewStorageServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}

func (e Endpoints) VolumeService() (volumeserviceconnect.VolumeServiceClient, *network.ConnectConn, error) {
	conn, err := network.NewConnectConn(e.VolumeServiceAPI, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating volume service client: %w", err)
	}

	return volumeserviceconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options), conn, nil
}
