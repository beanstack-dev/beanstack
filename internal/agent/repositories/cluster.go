package repositories

import (
	"context"
	"errors"
)

type Cluster struct {
	Base
	ip string
}

func NewCluster(ip string) *Cluster {
	return &Cluster{
		Base: NewBase(),
		ip:   ip,
	}
}

func NewClusterFromDB(ip string, base Base) *Cluster {
	return &Cluster{
		Base: base,
		ip:   ip,
	}
}

func (c *Cluster) GetIp() string {
	return c.ip
}

type ClusterFilter struct {
}

func NewClusterFilter() *ClusterFilter {
	return &ClusterFilter{}
}

func (f *ClusterFilter) clone() *ClusterFilter {
	clone := *f
	return &clone
}

var ErrClusterNotFound = errors.New("cluster not found")

type ClusterRepository interface {
	Any(ctx context.Context, filter *ClusterFilter) (bool, error)
	First(ctx context.Context, filter *ClusterFilter) (*Cluster, error)
	Insert(ctx context.Context, cluster *Cluster) error
}
