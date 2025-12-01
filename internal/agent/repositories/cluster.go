package repositories

import (
	"context"
	"errors"
)

type Cluster struct {
	Base
	address string
}

func NewCluster(address string) *Cluster {
	return &Cluster{
		Base:    NewBase(),
		address: address,
	}
}

func NewClusterFromDB(address string, base Base) *Cluster {
	return &Cluster{
		Base:    base,
		address: address,
	}
}

func (c *Cluster) GetAddress() string {
	return c.address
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
	FirstOrNil(ctx context.Context, filter *ClusterFilter) (*Cluster, error)
	First(ctx context.Context, filter *ClusterFilter) (*Cluster, error)
	Insert(ctx context.Context, cluster *Cluster) error
}
