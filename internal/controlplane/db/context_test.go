package db

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseConstraintViolationReadsTheKindAndNameFromSQLitesMessage(t *testing.T) {
	t.Parallel()

	for message, want := range map[string]ConstraintViolation{
		"UNIQUE constraint failed: ip_addresses.network_id, ip_addresses.address": {Kind: ConstraintUnique, Name: "uq_ip_addresses_network_id_address"},
		"UNIQUE constraint failed: volumes.name":                                  {Kind: ConstraintUnique, Name: "uq_volumes_name"},
		"UNIQUE constraint failed: index 'ip_addresses_external_unique'":          {Kind: ConstraintUnique, Name: "ip_addresses_external_unique"},
		"FOREIGN KEY constraint failed":                                           {Kind: ConstraintReferenced, Name: ""},
		"missing reference: fk_volumes_node_id":                                   {Kind: ConstraintForeignKey, Name: "fk_volumes_node_id"},
		"CHECK constraint failed: ck_volumes_size":                                {Kind: ConstraintCheck, Name: "ck_volumes_size"},
		"NOT NULL constraint failed: volumes.pool_id":                             {Kind: ConstraintNotNull, Name: "volumes.pool_id"},
		"optimistic lock failed: pools(abc) version mismatch":                     {Kind: ConstraintOptimisticLock, Name: ""},
		"disk I/O error": {Kind: ConstraintUnknown, Name: ""},
	} {
		t.Run(message, func(t *testing.T) {
			t.Parallel()

			// act
			violation := ParseConstraintViolation(message)

			// assert
			assert.Equal(t, want.Kind, violation.Kind)
			assert.Equal(t, want.Name, violation.Name)
		})
	}
}
