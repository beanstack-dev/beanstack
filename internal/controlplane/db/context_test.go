package db

import "testing"

func TestParseConstraintViolation(t *testing.T) {
	cases := []struct {
		msg  string
		kind ConstraintKind
		name string
	}{
		{"UNIQUE constraint failed: ip_addresses.network_id, ip_addresses.address", ConstraintUnique, "uq_ip_addresses_network_id_address"},
		{"UNIQUE constraint failed: volumes.name", ConstraintUnique, "uq_volumes_name"},
		{"UNIQUE constraint failed: index 'ip_addresses_external_unique'", ConstraintUnique, "ip_addresses_external_unique"},
		{"FOREIGN KEY constraint failed", ConstraintReferenced, ""},
		{"missing reference: fk_volumes_node_id", ConstraintForeignKey, "fk_volumes_node_id"},
		{"CHECK constraint failed: ck_volumes_size", ConstraintCheck, "ck_volumes_size"},
		{"NOT NULL constraint failed: volumes.pool_id", ConstraintNotNull, "volumes.pool_id"},
		{"optimistic lock failed: pools(abc) version mismatch", ConstraintOptimisticLock, ""},
		{"disk I/O error", ConstraintUnknown, ""},
	}

	for _, c := range cases {
		violation := ParseConstraintViolation(c.msg)
		if violation.Kind != c.kind || violation.Name != c.name {
			t.Errorf("%q parsed as {%s %q}, want {%s %q}", c.msg, violation.Kind, violation.Name, c.kind, c.name)
		}
	}
}
