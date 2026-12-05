package pooldriver

import (
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/repositories"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/ceph/go-ceph/rados"
)

const ownershipMarkerKey = "beanstack-pool-id"

type cephDriver struct{}

func (d *cephDriver) Create(ctx context.Context, pool *repositories.Pool) error {
	details, err := cephDetailsOf(pool)
	if err != nil {
		return err
	}

	if !details.Owned {
		return nil
	}

	conn, err := connect()
	if err != nil {
		return err
	}
	defer conn.Shutdown()

	exists, err := poolExists(conn, details.Pool)
	if err != nil {
		return err
	}

	if exists {
		marker, err := getOwnershipMarker(conn, details.Pool)
		if err != nil {
			return err
		}

		if marker == pool.GetId().String() {
			return nil
		}

		return fmt.Errorf("rbd pool %q already exists and is not owned by this pool, refusing to adopt it", details.Pool)
	}

	err = conn.MakePool(details.Pool)
	if err != nil {
		return fmt.Errorf("creating rbd pool %q: %w", details.Pool, err)
	}

	err = enableRbdApplication(conn, details.Pool)
	if err != nil {
		return err
	}

	err = setOwnershipMarker(conn, details.Pool, pool.GetId().String())
	if err != nil {
		return err
	}

	return nil
}

func (d *cephDriver) Delete(ctx context.Context, pool *repositories.Pool) error {
	details, err := cephDetailsOf(pool)
	if err != nil {
		return err
	}

	if !details.Owned {
		return nil
	}

	conn, err := connect()
	if err != nil {
		return err
	}
	defer conn.Shutdown()

	exists, err := poolExists(conn, details.Pool)
	if err != nil {
		return err
	}

	if !exists {
		return nil
	}

	marker, err := getOwnershipMarker(conn, details.Pool)
	if err != nil {
		return err
	}

	if marker != pool.GetId().String() {
		return fmt.Errorf("rbd pool %q does not carry this pool's ownership marker, refusing to delete it", details.Pool)
	}

	err = conn.DeletePool(details.Pool)
	if err != nil {
		return fmt.Errorf("deleting rbd pool %q: %w", details.Pool, err)
	}

	return nil
}

func cephDetailsOf(pool *repositories.Pool) (*repositories.CephPoolDetails, error) {
	details, ok := pool.GetDetails().(*repositories.CephPoolDetails)
	if !ok {
		return nil, fmt.Errorf("pool %s has driver ceph but details of type %T", pool.GetId(), pool.GetDetails())
	}

	return details, nil
}

func connect() (*rados.Conn, error) {
	conn, err := rados.NewConn()
	if err != nil {
		return nil, fmt.Errorf("creating rados connection: %w", err)
	}

	if config.C.CephConfigPath != "" {
		err = conn.ReadConfigFile(config.C.CephConfigPath)
	} else {
		err = conn.ReadDefaultConfigFile()
	}

	if err != nil {
		return nil, fmt.Errorf("reading ceph config: %w", err)
	}

	err = conn.Connect()
	if err != nil {
		return nil, fmt.Errorf("connecting to rados: %w", err)
	}

	return conn, nil
}

func poolExists(conn *rados.Conn, name string) (bool, error) {
	pools, err := conn.ListPools()
	if err != nil {
		return false, fmt.Errorf("listing rbd pools: %w", err)
	}

	return slices.Contains(pools, name), nil
}

func enableRbdApplication(conn *rados.Conn, name string) error {
	command, err := json.Marshal(map[string]string{
		"prefix": "osd pool application enable",
		"pool":   name,
		"app":    "rbd",
	})
	if err != nil {
		return fmt.Errorf("marshaling mon command: %w", err)
	}

	_, info, err := conn.MonCommand(command)
	if err != nil {
		return fmt.Errorf("enabling rbd application on pool %q: %w (%s)", name, err, info)
	}

	return nil
}

func setOwnershipMarker(conn *rados.Conn, name string, poolId string) error {
	command, err := json.Marshal(map[string]string{
		"prefix": "osd pool application set",
		"pool":   name,
		"app":    "rbd",
		"key":    ownershipMarkerKey,
		"value":  poolId,
	})
	if err != nil {
		return fmt.Errorf("marshaling mon command: %w", err)
	}

	_, info, err := conn.MonCommand(command)
	if err != nil {
		return fmt.Errorf("setting ownership marker on pool %q: %w (%s)", name, err, info)
	}

	return nil
}

func getOwnershipMarker(conn *rados.Conn, name string) (string, error) {
	command, err := json.Marshal(map[string]string{
		"prefix": "osd pool application get",
		"pool":   name,
		"format": "json",
	})
	if err != nil {
		return "", fmt.Errorf("marshaling mon command: %w", err)
	}

	buffer, info, err := conn.MonCommand(command)
	if err != nil {
		return "", fmt.Errorf("reading application metadata of pool %q: %w (%s)", name, err, info)
	}

	var applications map[string]map[string]string

	err = json.Unmarshal(buffer, &applications)
	if err != nil {
		return "", fmt.Errorf("unmarshaling application metadata of pool %q: %w", name, err)
	}

	return applications["rbd"][ownershipMarkerKey], nil
}
