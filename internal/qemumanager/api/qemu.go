package api

import qemu "beanstack/api/qemumanager"

type QemuServiceServer struct {
	qemu.UnimplementedQemuServiceServer
}

func NewQemuServiceServer() *QemuServiceServer {
	return &QemuServiceServer{}
}
