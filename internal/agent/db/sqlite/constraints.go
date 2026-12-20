package sqlite

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/models"
	"errors"
	"fmt"
)

var errUnmappedConstraint = errors.New("unmapped constraint")

func constraintError(violation db.ConstraintViolation) error {
	switch violation.Kind {
	case db.ConstraintUnique:
		return uniqueError(violation.Name)

	case db.ConstraintForeignKey, db.ConstraintCheck, db.ConstraintNotNull, db.ConstraintUnknown:
		return nil

	default:
		return fmt.Errorf("%w: unknown constraint kind %q", errUnmappedConstraint, violation.Kind)
	}
}

func uniqueError(name string) error {
	switch name {
	case "uq_vms_id":
		return models.ErrVMIDTaken

	case "uq_microvms_id":
		return models.ErrMicroVMIDTaken

	case "uq_containers_id":
		return models.ErrContainerIDTaken

	case "uq_networks_id":
		return models.ErrNetworkIDTaken

	case "uq_network_adapters_id":
		return models.ErrNetworkAdapterIDTaken

	case "uq_network_adapters_adapter_key":
		return models.ErrNetworkAdapterKeyTaken

	case "uq_network_adapters_vm_id_network_id":
		return models.ErrNetworkListedTwice

	case "uq_container_uid_ranges_block":
		return models.ErrContainerUIDRangeBlockContended

	default:
		return fmt.Errorf("%w: unique %q", errUnmappedConstraint, name)
	}
}

func tableOf(itemType int) (string, error) {
	switch itemType {
	case db.VMType:
		return "vms", nil

	case db.NetworkType:
		return "networks", nil

	case db.NetworkAdapterType:
		return "network_adapters", nil

	case db.ContainerType:
		return "containers", nil

	case db.MicroVMType:
		return "microvms", nil

	case db.ContainerUIDRangeType:
		return "container_uid_ranges", nil

	default:
		return "", fmt.Errorf("unknown item type: %d", itemType)
	}
}
