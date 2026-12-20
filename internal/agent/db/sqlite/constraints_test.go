package sqlite

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/models"
	"database/sql"
	"errors"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConstraintErrorMapsEveryUniqueConstraintOfTheSchemaToADomainError(t *testing.T) {
	t.Parallel()

	cases := map[string]error{
		"uq_vms_id":                            models.ErrVMIDTaken,
		"uq_microvms_id":                       models.ErrMicroVMIDTaken,
		"uq_containers_id":                     models.ErrContainerIDTaken,
		"uq_networks_id":                       models.ErrNetworkIDTaken,
		"uq_network_adapters_id":               models.ErrNetworkAdapterIDTaken,
		"uq_network_adapters_adapter_key":      models.ErrNetworkAdapterKeyTaken,
		"uq_network_adapters_vm_id_network_id": models.ErrNetworkListedTwice,
		"uq_container_uid_ranges_block":        models.ErrContainerUIDRangeBlockContended,
	}

	for name, expected := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			err := constraintError(db.ConstraintViolation{Kind: db.ConstraintUnique, Name: name}, "")

			// assert
			assert.ErrorIs(t, err, expected)
		})
	}
}

func TestConstraintErrorAnswersAnUnmappedUniqueConstraintAsAnError(t *testing.T) {
	t.Parallel()

	// act
	err := constraintError(db.ConstraintViolation{Kind: db.ConstraintUnique, Name: "uq_vms_serial_number"}, "vms")

	// assert
	assert.ErrorIs(t, err, errUnmappedConstraint)
}

func TestSaveChangesErrorTranslatesADuplicateInsertOfARealDatabase(t *testing.T) {
	t.Parallel()

	// arrange
	database, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	_, err = database.Exec("create table vms (id text not null primary key)")
	require.NoError(t, err)

	_, err = database.Exec("insert into vms values ('a')")
	require.NoError(t, err)

	_, duplicate := database.Exec("insert into vms values ('a')")
	require.Error(t, duplicate)

	// act
	err = saveChangesError(db.VMType, duplicate)

	// assert
	assert.ErrorIs(t, err, models.ErrVMIDTaken)

	var saveErr db.SaveChangesError

	require.True(t, errors.As(err, &saveErr))
	assert.Equal(t, "vms", saveErr.Table)
}

func TestSaveChangesErrorKeepsAConcurrentUpdateRecognizable(t *testing.T) {
	t.Parallel()

	// act
	err := saveChangesError(db.VMType, models.ErrConcurrentUpdate)

	// assert
	assert.ErrorIs(t, err, models.ErrConcurrentUpdate)
}

func TestConstraintErrorAnswersAMissingReferenceWithTheNotFoundErrorOfItsParent(t *testing.T) {
	t.Parallel()

	cases := map[string]error{
		"fk_network_adapters_vm_id":            models.ErrVMNotFound,
		"fk_network_adapters_microvm_id":       models.ErrMicroVMNotFound,
		"fk_network_adapters_container_id":     models.ErrContainerNotFound,
		"fk_network_adapters_network_id":       models.ErrNetworkNotFound,
		"fk_container_uid_ranges_container_id": models.ErrContainerNotFound,
	}

	for name, expected := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			err := constraintError(db.ConstraintViolation{Kind: db.ConstraintForeignKey, Name: name}, "network_adapters")

			// assert
			assert.ErrorIs(t, err, expected)
		})
	}
}

func TestConstraintErrorAnswersAStillReferencedParentWithItsInUseError(t *testing.T) {
	t.Parallel()

	cases := map[string]error{
		"vms":        models.ErrVMInUse,
		"microvms":   models.ErrMicroVMInUse,
		"containers": models.ErrContainerInUse,
		"networks":   models.ErrNetworkInUse,
	}

	for table, expected := range cases {
		t.Run(table, func(t *testing.T) {
			t.Parallel()

			// act
			err := constraintError(db.ConstraintViolation{Kind: db.ConstraintReferenced}, table)

			// assert
			assert.ErrorIs(t, err, expected)
		})
	}
}

func TestSaveChangesErrorTranslatesDeletingANetworkWithAdaptersOfARealSchema(t *testing.T) {
	t.Parallel()

	// arrange
	database, _ := migratedSchema(t)

	_, err := database.Exec(`insert into networks (id, version, kind, details, nat_enabled, subnet, ipam_mode, dns_mode, dns_nameservers, config_version) values ('n', 0, '', '', 0, '', '', '', '', 0)`)
	require.NoError(t, err)

	_, err = database.Exec(`insert into network_adapters (id, version, network_id, adapter_key, mac_address, fixed_addresses, floating_addresses, config_version) values ('a', 0, 'n', 'k', 'm', '', '', 0)`)
	require.NoError(t, err)

	_, blocked := database.Exec(`delete from networks where id = 'n'`)
	require.Error(t, blocked)

	// act
	err = saveChangesError(db.NetworkType, blocked)

	// assert
	assert.ErrorIs(t, err, models.ErrNetworkInUse)
}

func TestSaveChangesErrorTranslatesAnAdapterOfAMissingNetworkOfARealSchema(t *testing.T) {
	t.Parallel()

	// arrange
	database, _ := migratedSchema(t)

	_, missing := database.Exec(`insert into network_adapters (id, version, network_id, adapter_key, mac_address, fixed_addresses, floating_addresses, config_version) values ('a', 0, 'nope', 'k', 'm', '', '', 0)`)
	require.Error(t, missing)

	// act
	err := saveChangesError(db.NetworkAdapterType, missing)

	// assert
	assert.ErrorIs(t, err, models.ErrNetworkNotFound)
}
