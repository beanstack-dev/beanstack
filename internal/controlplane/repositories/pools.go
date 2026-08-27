package repositories

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"reflect"

	"github.com/google/uuid"
)

type PoolDriver string

const (
	PoolDriverCeph  PoolDriver = "ceph"
	PoolDriverLocal PoolDriver = "local"
)

type PoolDetails interface {
	IsDirty() bool
}

type CephPoolDetails struct {
	Pool  string `json:"pool"`
	Owned bool   `json:"owned"`
}

func NewCephPoolDetails(pool string, owned bool) *CephPoolDetails {
	return &CephPoolDetails{
		Pool:  pool,
		Owned: owned,
	}
}

func (d *CephPoolDetails) IsDirty() bool {
	return false
}

type LocalPoolDetails struct {
}

func NewLocalPoolDetails() *LocalPoolDetails {
	return &LocalPoolDetails{}
}

func (d *LocalPoolDetails) IsDirty() bool {
	return false
}

type Pool struct {
	Base
	name string

	driver  PoolDriver
	details PoolDetails
}

func driverOf(details PoolDetails) PoolDriver {
	switch details.(type) {
	case *CephPoolDetails:
		return PoolDriverCeph
	case *LocalPoolDetails:
		return PoolDriverLocal
	default:
		logging.Logger.Panicf("unsupported pool details: %q", reflect.TypeOf(details).Name())
		return ""
	}
}

func NewPool(id uuid.UUID, name string, details PoolDetails) *Pool {
	return &Pool{
		Base:    NewBaseWithId(id),
		name:    name,
		driver:  driverOf(details),
		details: details,
	}
}

func NewPoolFromDB(name string, details PoolDetails, base Base) *Pool {
	return &Pool{
		Base:    base,
		name:    name,
		driver:  driverOf(details),
		details: details,
	}
}

func (p *Pool) GetName() string {
	return p.name
}

func (p *Pool) GetDriver() PoolDriver {
	return p.driver
}

func (p *Pool) GetDetails() PoolDetails {
	return p.details
}

type PoolFilter struct {
	ids  *[]uuid.UUID
	name *string
}

func NewPoolFilter() *PoolFilter {
	return &PoolFilter{}
}

func (f *PoolFilter) Clone() *PoolFilter {
	clone := *f
	return &clone
}

func (f *PoolFilter) WithId(id uuid.UUID) *PoolFilter {
	result := f.Clone()
	result.ids = &[]uuid.UUID{id}
	return result
}

func (f *PoolFilter) WithIds(ids []uuid.UUID) *PoolFilter {
	result := f.Clone()
	result.ids = &ids
	return result
}

func (f *PoolFilter) HasIds() bool {
	return f.ids != nil
}

func (f *PoolFilter) GetIds() []uuid.UUID {
	return pointer.DerefOrZero(f.ids)
}

func (f *PoolFilter) WithName(name string) *PoolFilter {
	result := f.Clone()
	result.name = &name
	return result
}

func (f *PoolFilter) HasName() bool {
	return f.name != nil
}

func (f *PoolFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
}

var ErrPoolNotFound = errors.New("pool not found")

type PoolRepository interface {
	Any(ctx context.Context, filter *PoolFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *PoolFilter) (*Pool, error)
	First(ctx context.Context, filter *PoolFilter) (*Pool, error)
	Find(ctx context.Context, id uuid.UUID) (*Pool, error)
	List(ctx context.Context, filter *PoolFilter) ([]*Pool, error)
	Insert(pool *Pool)
	Delete(pool *Pool)
}
