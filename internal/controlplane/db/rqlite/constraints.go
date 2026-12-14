package rqlite

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"errors"
	"fmt"
)

var errUnmappedConstraint = errors.New("unmapped constraint")

func constraintError(violation db.ConstraintViolation, table string) error {
	switch violation.Kind {
	case db.ConstraintForeignKey:
		return foreignKeyError(violation.Name)

	case db.ConstraintUnique:
		return uniqueError(violation.Name)

	case db.ConstraintReferenced:
		return referencedError(table)

	case db.ConstraintOptimisticLock:
		return models.ErrConcurrentUpdate

	case db.ConstraintCheck, db.ConstraintNotNull, db.ConstraintUnknown:
		return nil

	default:
		return fmt.Errorf("%w: unknown constraint kind %q", errUnmappedConstraint, violation.Kind)
	}
}

func foreignKeyError(name string) error {
	switch name {
	case "fk_instances_node_id", "fk_networks_node_id", "fk_volumes_node_id":
		return models.ErrNodeNotFound

	case "fk_instances_image_id":
		return models.ErrImageNotFound

	case "fk_network_adapters_instance_id", "fk_instance_reconciliation_states_instance_id", "fk_volumes_attached_instance_id":
		return models.ErrInstanceNotFound

	case "fk_network_adapters_network_id", "fk_vnis_network_id", "fk_ip_addresses_network_id":
		return models.ErrNetworkNotFound

	case "fk_ip_addresses_network_adapter_id", "fk_ip_addresses_desired_network_adapter_id":
		return models.ErrNetworkAdapterNotFound

	case "fk_volumes_pool_id":
		return models.ErrPoolNotFound

	default:
		return fmt.Errorf("%w: foreign key %q", errUnmappedConstraint, name)
	}
}

func uniqueError(name string) error {
	switch name {
	case "uq_ip_addresses_network_id_address":
		return models.ErrIPAddressContended

	case "uq_vnis_vni":
		return models.ErrVniContended

	case "uq_nodes_machine_id":
		return models.ErrNodeMachineIDTaken

	case "uq_nodes_address":
		return models.ErrNodeAddressTaken

	case "uq_instances_name":
		return models.ErrInstanceNameTaken

	case "uq_networks_name":
		return models.ErrNetworkNameTaken

	case "uq_networks_id":
		return models.ErrNetworkIDTaken

	case "uq_images_type_name":
		return models.ErrImageNameTaken

	case "uq_ip_addresses_name":
		return models.ErrVipNameTaken

	case "uq_ip_addresses_address":
		return models.ErrExternalVipAddressTaken

	case "uq_pools_name":
		return models.ErrPoolNameTaken

	case "uq_pools_id":
		return models.ErrPoolIDTaken

	case "uq_volumes_name":
		return models.ErrVolumeNameTaken

	default:
		return fmt.Errorf("%w: unique %q", errUnmappedConstraint, name)
	}
}

func referencedError(table string) error {
	switch table {
	case "nodes":
		return models.ErrNodeInUse

	case "instances":
		return models.ErrInstanceInUse

	case "networks":
		return models.ErrNetworkInUse

	case "network_adapters":
		return models.ErrNetworkAdapterInUse

	case "pools":
		return models.ErrPoolInUse

	default:
		return fmt.Errorf("%w: no in-use error for table %q", errUnmappedConstraint, table)
	}
}
