package db

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseConstraintViolationNamesAUniqueConstraintAfterItsTableAndColumns(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		message   string
		violation ConstraintViolation
	}{
		"a primary key":             {"UNIQUE constraint failed: vms.id", ConstraintViolation{Kind: ConstraintUnique, Name: "uq_vms_id"}},
		"a column pair":             {"UNIQUE constraint failed: network_adapters.vm_id, network_adapters.network_id", ConstraintViolation{Kind: ConstraintUnique, Name: "uq_network_adapters_vm_id_network_id"}},
		"a missing reference":       {"missing reference: fk_network_adapters_vm_id", ConstraintViolation{Kind: ConstraintForeignKey, Name: "fk_network_adapters_vm_id"}},
		"a parent still referenced": {"FOREIGN KEY constraint failed", ConstraintViolation{Kind: ConstraintReferenced}},
		"a check":                   {"CHECK constraint failed: positive_size", ConstraintViolation{Kind: ConstraintCheck, Name: "positive_size"}},
		"a missing value":           {"NOT NULL constraint failed: vms.image", ConstraintViolation{Kind: ConstraintNotNull, Name: "vms.image"}},
		"anything else":             {"disk I/O error", ConstraintViolation{Kind: ConstraintUnknown}},
	}

	for description, c := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			violation := ParseConstraintViolation(c.message)

			// assert
			assert.Equal(t, c.violation, violation)
		})
	}
}
