package repositories

import (
	"beanstack/internal/utils/change"
	"context"
	"errors"
)

type ClusterChange int

const (
	ClusterAddressChange ClusterChange = iota
)

type Cluster struct {
	Base
	change.List[ClusterChange]
	address string
}

func NewCluster(address string) *Cluster {
	return &Cluster{
		Base:    NewBase(),
		List:    change.NewChanges[ClusterChange](),
		address: address,
	}
}

func NewClusterFromDB(address string, base Base) *Cluster {
	return &Cluster{
		Base:    base,
		List:    change.NewChanges[ClusterChange](),
		address: address,
	}
}

func (c *Cluster) GetAddress() string {
	return c.address
}

func (c *Cluster) SetAddress(address string) {
	if address == c.address {
		return
	}

	c.address = address
	c.TrackChange(ClusterAddressChange)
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
	Update(ctx context.Context, cluster *Cluster) error
}
