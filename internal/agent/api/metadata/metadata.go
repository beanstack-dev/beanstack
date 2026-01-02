package metadata

import proto "beanstack/api/agent/metadata"

type MetadataServiceServer struct {
	proto.UnimplementedMetadataServiceServer
}

func NewMetadataServiceServer() *MetadataServiceServer {
	return &MetadataServiceServer{}
}
