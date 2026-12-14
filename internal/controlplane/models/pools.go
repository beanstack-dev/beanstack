package models

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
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

var ErrPoolNotFound = errors.New("pool not found")

var ErrPoolNameTaken = errors.New("a pool with this name already exists")

var ErrPoolIDTaken = errors.New("a pool with this id already exists")

var (
	ErrPoolNotReady                  = errors.New("pool is not ready")
	ErrCephVolumeDriverUnimplemented = errors.New("the ceph volume driver is not implemented yet")
)

var ErrPoolInUse = errors.New("pool is still in use")

var ErrPoolHasVolumes = errors.New("pool still has volumes, delete them first")
