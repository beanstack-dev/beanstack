package rqlite

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"errors"
	"fmt"
)

var errUnmappedConstraint = errors.New("unmapped constraint")

func constraintError(violation db.ConstraintViolation) error {
	switch violation.Kind {
	case db.ConstraintForeignKey:
		return foreignKeyError(violation.Name)

	case db.ConstraintUnique:
		return uniqueError(violation.Name)

	case db.ConstraintReferenced, db.ConstraintCheck, db.ConstraintNotNull, db.ConstraintOptimisticLock, db.ConstraintUnknown:
		return nil

	default:
		return fmt.Errorf("%w: unknown constraint kind %q", errUnmappedConstraint, violation.Kind)
	}
}

func foreignKeyError(name string) error {
	switch name {
	case "fk_instances_node_id", "fk_networks_node_id", "fk_volumes_node_id":
		return repositories.ErrNodeNotFound

	case "fk_instances_image_id":
		return repositories.ErrImageNotFound

	case "fk_network_adapters_instance_id", "fk_instance_reconciliation_states_instance_id", "fk_volumes_attached_instance_id":
		return repositories.ErrInstanceNotFound

	case "fk_network_adapters_network_id", "fk_vnis_network_id", "fk_ip_addresses_network_id":
		return repositories.ErrNetworkNotFound

	case "fk_ip_addresses_network_adapter_id", "fk_ip_addresses_desired_network_adapter_id":
		return repositories.ErrNetworkAdapterNotFound

	case "fk_volumes_pool_id":
		return repositories.ErrPoolNotFound

	default:
		return fmt.Errorf("%w: foreign key %q", errUnmappedConstraint, name)
	}
}

func uniqueError(name string) error {
	switch name {
	case "uq_ip_addresses_network_id_address":
		return repositories.ErrIPAddressContended

	case "uq_vnis_vni":
		return repositories.ErrVniContended

	case "uq_nodes_machine_id":
		return repositories.ErrNodeMachineIDTaken

	case "uq_nodes_address":
		return repositories.ErrNodeAddressTaken

	case "uq_instances_name":
		return repositories.ErrInstanceNameTaken

	case "uq_networks_name":
		return repositories.ErrNetworkNameTaken

	case "uq_networks_id":
		return repositories.ErrNetworkIDTaken

	case "uq_images_type_name":
		return repositories.ErrImageNameTaken

	case "uq_ip_addresses_name":
		return repositories.ErrVipNameTaken

	case "uq_ip_addresses_address":
		return repositories.ErrExternalVipAddressTaken

	case "uq_pools_name":
		return repositories.ErrPoolNameTaken

	case "uq_pools_id":
		return repositories.ErrPoolIDTaken

	case "uq_volumes_name":
		return repositories.ErrVolumeNameTaken

	default:
		return fmt.Errorf("%w: unique %q", errUnmappedConstraint, name)
	}
}
