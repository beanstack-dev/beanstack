package repositories

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/change"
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

type PoolScope string

const (
	PoolScopeDistributed PoolScope = "distributed"
	PoolScopeNodeLocal   PoolScope = "nodelocal"
)

func scopeOf(driver PoolDriver) PoolScope {
	switch driver {
	case PoolDriverCeph:
		return PoolScopeDistributed
	case PoolDriverLocal:
		return PoolScopeNodeLocal
	default:
		logging.Logger.Panicf("unsupported pool driver: %q", driver)
		return ""
	}
}

type PoolStatus string

const (
	PoolStatusPending  PoolStatus = "pending"
	PoolStatusReady    PoolStatus = "ready"
	PoolStatusDeleting PoolStatus = "deleting"
)

type PoolChange int

const (
	PoolStatusChange PoolChange = iota
	PoolStatusErrorChange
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

type LocalPoolDetails struct{}

func NewLocalPoolDetails() *LocalPoolDetails {
	return &LocalPoolDetails{}
}

func (d *LocalPoolDetails) IsDirty() bool {
	return false
}

type Pool struct {
	Base
	change.List[PoolChange]
	name string

	driver  PoolDriver
	scope   PoolScope
	details PoolDetails

	status      PoolStatus
	statusError *string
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
	driver := driverOf(details)

	return &Pool{
		Base:    NewBaseWithID(id),
		List:    change.NewChanges[PoolChange](),
		name:    name,
		driver:  driver,
		scope:   scopeOf(driver),
		details: details,
		status:  PoolStatusPending,
	}
}

func NewPoolFromDB(name string, details PoolDetails, scope PoolScope, status PoolStatus, statusError *string, base Base) *Pool {
	return &Pool{
		Base:        base,
		List:        change.NewChanges[PoolChange](),
		name:        name,
		driver:      driverOf(details),
		scope:       scope,
		details:     details,
		status:      status,
		statusError: statusError,
	}
}

func (p *Pool) GetName() string {
	return p.name
}

func (p *Pool) GetDriver() PoolDriver {
	return p.driver
}

func (p *Pool) GetScope() PoolScope {
	return p.scope
}

func (p *Pool) GetDetails() PoolDetails {
	return p.details
}

func (p *Pool) GetStatus() PoolStatus {
	return p.status
}

func (p *Pool) SetStatus(status PoolStatus) {
	if p.status == status {
		return
	}

	p.status = status
	p.TrackChange(PoolStatusChange)
}

func (p *Pool) GetStatusError() *string {
	return p.statusError
}

func (p *Pool) SetStatusError(statusError *string) {
	if pointer.DerefOrZero(p.statusError) == pointer.DerefOrZero(statusError) {
		return
	}

	p.statusError = statusError
	p.TrackChange(PoolStatusErrorChange)
}

type PoolFilter struct {
	ids      *[]uuid.UUID
	name     *string
	scope    *PoolScope
	statuses *[]PoolStatus
}

func NewPoolFilter() *PoolFilter {
	return &PoolFilter{}
}

func (f *PoolFilter) Clone() *PoolFilter {
	clone := *f
	return &clone
}

func (f *PoolFilter) WithID(id uuid.UUID) *PoolFilter {
	result := f.Clone()
	result.ids = &[]uuid.UUID{id}

	return result
}

func (f *PoolFilter) WithIDs(ids []uuid.UUID) *PoolFilter {
	result := f.Clone()
	result.ids = &ids

	return result
}

func (f *PoolFilter) HasIDs() bool {
	return f.ids != nil
}

func (f *PoolFilter) GetIDs() []uuid.UUID {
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

func (f *PoolFilter) WithScope(scope PoolScope) *PoolFilter {
	result := f.Clone()
	result.scope = &scope

	return result
}

func (f *PoolFilter) HasScope() bool {
	return f.scope != nil
}

func (f *PoolFilter) GetScope() PoolScope {
	return pointer.DerefOrZero(f.scope)
}

func (f *PoolFilter) WithStatuses(statuses []PoolStatus) *PoolFilter {
	result := f.Clone()
	result.statuses = &statuses

	return result
}

func (f *PoolFilter) HasStatuses() bool {
	return f.statuses != nil
}

func (f *PoolFilter) GetStatuses() []PoolStatus {
	return pointer.DerefOrZero(f.statuses)
}

var ErrPoolNotFound = errors.New("pool not found")

var ErrPoolNameTaken = errors.New("a pool with this name already exists")

var ErrPoolIDTaken = errors.New("a pool with this id already exists")

type PoolRepository interface {
	Any(ctx context.Context, filter *PoolFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *PoolFilter) (*Pool, error)
	First(ctx context.Context, filter *PoolFilter) (*Pool, error)
	Find(ctx context.Context, id uuid.UUID) (*Pool, error)
	List(ctx context.Context, filter *PoolFilter) ([]*Pool, error)
	Insert(pool *Pool)
	Update(pool *Pool)
	Delete(pool *Pool)
}
