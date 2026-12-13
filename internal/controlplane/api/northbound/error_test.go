package northbound

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func saveChangesError(kind db.ConstraintKind, table string) db.SaveChangesError {
	return db.SaveChangesError{
		Msg:       "UNIQUE constraint failed: " + table + ".name",
		SQL:       "INSERT INTO " + table + " (id, name) VALUES (?, ?)",
		Table:     table,
		Violation: db.ConstraintViolation{Kind: kind, Name: "uq_" + table + "_name"},
	}
}

func TestMapErrAnswersAClientMessageWithoutSQL(t *testing.T) {
	t.Parallel()

	unique := func(domain error, table string) error {
		return fmt.Errorf("%w: %w", domain, saveChangesError(db.ConstraintUnique, table))
	}

	cases := map[string]struct {
		err     error
		code    connect.Code
		message string
	}{
		"a pool name that is taken":                {unique(repositories.ErrPoolNameTaken, "pools"), connect.CodeAlreadyExists, "a pool with this name already exists"},
		"a volume name that is taken":              {unique(repositories.ErrVolumeNameTaken, "volumes"), connect.CodeAlreadyExists, "a volume with this name already exists"},
		"a network name that is taken":             {unique(repositories.ErrNetworkNameTaken, "networks"), connect.CodeAlreadyExists, "a network with this name already exists"},
		"an instance name that is taken":           {unique(repositories.ErrInstanceNameTaken, "instances"), connect.CodeAlreadyExists, "an instance with this name already exists"},
		"an image name that is taken":              {unique(repositories.ErrImageNameTaken, "images"), connect.CodeAlreadyExists, "an image of this type with this name already exists"},
		"a vip name that is taken":                 {unique(repositories.ErrVipNameTaken, "ip_addresses"), connect.CodeAlreadyExists, "a vip with this name already exists"},
		"an external vip address that is taken":    {unique(repositories.ErrExternalVipAddressTaken, "ip_addresses"), connect.CodeAlreadyExists, "an external vip with this address already exists"},
		"a node machine id that has joined":        {unique(repositories.ErrNodeMachineIDTaken, "nodes"), connect.CodeAlreadyExists, "a node with this machine id has already joined"},
		"a node address that has joined":           {unique(repositories.ErrNodeAddressTaken, "nodes"), connect.CodeAlreadyExists, "a node with this address has already joined"},
		"an address lost to a parallel allocation": {unique(repositories.ErrIPAddressContended, "ip_addresses"), connect.CodeAborted, "address contended"},
		"a vni lost to a parallel allocation":      {unique(repositories.ErrVniContended, "vnis"), connect.CodeAborted, "vni contended"},
		"an unmapped unique":                       {saveChangesError(db.ConstraintUnique, "pools"), connect.CodeInternal, "internal error"},
		"a parent that is still referenced":        {saveChangesError(db.ConstraintReferenced, "networks"), connect.CodeFailedPrecondition, "network is still in use"},
		"an optimistic lock lost":                  {saveChangesError(db.ConstraintOptimisticLock, "pools"), connect.CodeAborted, "concurrent update"},
		"a not null violation":                     {saveChangesError(db.ConstraintNotNull, "pools"), connect.CodeInternal, "internal error"},
		"an unknown constraint kind":               {saveChangesError("surprise", "pools"), connect.CodeInternal, "internal error"},
	}

	for description, c := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			mapped := mapErr(c.err)

			// assert
			var connectErr *connect.Error
			require.True(t, errors.As(mapped, &connectErr))
			assert.Equal(t, c.code, connectErr.Code())
			assert.Equal(t, c.message, connectErr.Message())
			assert.NotContains(t, connectErr.Message(), "INSERT")
		})
	}
}

func TestMapErrKeepsTheCauseOfAnInternalError(t *testing.T) {
	t.Parallel()

	// arrange
	cause := saveChangesError(db.ConstraintNotNull, "pools")

	// act
	mapped := mapErr(cause)

	// assert
	var saveErr db.SaveChangesError
	require.True(t, errors.As(mapped, &saveErr))
	assert.Equal(t, cause, saveErr)
}
