package pool

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"fmt"
)

type CephDetails struct {
	Pool  string `json:"pool" yaml:"pool"`
	Owned bool   `json:"owned" yaml:"owned"`
}

type Item struct {
	ID          string       `json:"id" yaml:"id"`
	Name        string       `json:"name" yaml:"name"`
	Driver      string       `json:"driver" yaml:"driver"`
	Ceph        *CephDetails `json:"ceph,omitempty" yaml:"ceph,omitempty"`
	Scope       string       `json:"scope" yaml:"scope"`
	Status      string       `json:"status" yaml:"status"`
	StatusError *string      `json:"statusError" yaml:"statusError"`
}

func (p Item) DriverCell() string {
	if p.Ceph == nil {
		return p.Driver
	}

	return fmt.Sprintf("%s(%s)", p.Driver, p.Ceph.Pool)
}

func (p Item) StatusErrorCell() string {
	if p.StatusError == nil {
		return ""
	}

	return *p.StatusError
}

func formatPoolScope(scope types.PoolScope) (string, error) {
	switch scope {
	case types.PoolScope_POOL_SCOPE_DISTRIBUTED:
		return "distributed", nil

	case types.PoolScope_POOL_SCOPE_NODE_LOCAL:
		return "nodelocal", nil

	default:
		return "", fmt.Errorf("unknown pool scope: %s", scope)
	}
}

func formatPoolStatus(status types.PoolStatus) (string, error) {
	switch status {
	case types.PoolStatus_POOL_STATUS_PENDING:
		return "pending", nil

	case types.PoolStatus_POOL_STATUS_READY:
		return "ready", nil

	case types.PoolStatus_POOL_STATUS_DELETING:
		return "deleting", nil

	default:
		return "", fmt.Errorf("unknown pool status: %s", status)
	}
}

func poolItemOfListResponse(resp *northbound.ListPoolsResponse) (Item, error) {
	scope, err := formatPoolScope(resp.GetScope())
	if err != nil {
		return Item{}, err
	}

	status, err := formatPoolStatus(resp.GetStatus())
	if err != nil {
		return Item{}, err
	}

	item := Item{
		ID:          resp.GetId(),
		Name:        resp.GetName(),
		Scope:       scope,
		Status:      status,
		StatusError: resp.StatusError,
	}

	switch details := resp.GetDetails().(type) {
	case *northbound.ListPoolsResponse_Local:
		item.Driver = "local"

	case *northbound.ListPoolsResponse_Ceph:
		item.Driver = "ceph"
		item.Ceph = &CephDetails{
			Pool:  details.Ceph.GetPool(),
			Owned: details.Ceph.GetOwned(),
		}

	default:
		return Item{}, fmt.Errorf("unknown pool details: %T", resp.GetDetails())
	}

	return item, nil
}

func poolItemOfInspectResponse(resp *northbound.InspectPoolResponse) (Item, error) {
	scope, err := formatPoolScope(resp.GetScope())
	if err != nil {
		return Item{}, err
	}

	status, err := formatPoolStatus(resp.GetStatus())
	if err != nil {
		return Item{}, err
	}

	item := Item{
		ID:          resp.GetId(),
		Name:        resp.GetName(),
		Scope:       scope,
		Status:      status,
		StatusError: resp.StatusError,
	}

	switch details := resp.GetDetails().(type) {
	case *northbound.InspectPoolResponse_Local:
		item.Driver = "local"

	case *northbound.InspectPoolResponse_Ceph:
		item.Driver = "ceph"
		item.Ceph = &CephDetails{
			Pool:  details.Ceph.GetPool(),
			Owned: details.Ceph.GetOwned(),
		}

	default:
		return Item{}, fmt.Errorf("unknown pool details: %T", resp.GetDetails())
	}

	return item, nil
}
