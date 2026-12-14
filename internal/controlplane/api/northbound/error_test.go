package northbound

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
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

	translated := func(domain error, kind db.ConstraintKind, table string) error {
		return fmt.Errorf("%w: %w", domain, saveChangesError(kind, table))
	}

	unique := func(domain error, table string) error {
		return translated(domain, db.ConstraintUnique, table)
	}

	cases := map[string]struct {
		err     error
		code    connect.Code
		message string
	}{
		"a pool name that is taken":                {unique(models.ErrPoolNameTaken, "pools"), connect.CodeAlreadyExists, "a pool with this name already exists"},
		"a volume name that is taken":              {unique(models.ErrVolumeNameTaken, "volumes"), connect.CodeAlreadyExists, "a volume with this name already exists"},
		"a network name that is taken":             {unique(models.ErrNetworkNameTaken, "networks"), connect.CodeAlreadyExists, "a network with this name already exists"},
		"an instance name that is taken":           {unique(models.ErrInstanceNameTaken, "instances"), connect.CodeAlreadyExists, "an instance with this name already exists"},
		"an image name that is taken":              {unique(models.ErrImageNameTaken, "images"), connect.CodeAlreadyExists, "an image of this type with this name already exists"},
		"a vip name that is taken":                 {unique(models.ErrVipNameTaken, "ip_addresses"), connect.CodeAlreadyExists, "a vip with this name already exists"},
		"an external vip address that is taken":    {unique(models.ErrExternalVipAddressTaken, "ip_addresses"), connect.CodeAlreadyExists, "an external vip with this address already exists"},
		"a node machine id that has joined":        {unique(models.ErrNodeMachineIDTaken, "nodes"), connect.CodeAlreadyExists, "a node with this machine id has already joined"},
		"a node address that has joined":           {unique(models.ErrNodeAddressTaken, "nodes"), connect.CodeAlreadyExists, "a node with this address has already joined"},
		"an address lost to a parallel allocation": {unique(models.ErrIPAddressContended, "ip_addresses"), connect.CodeAborted, "address contended"},
		"a vni lost to a parallel allocation":      {unique(models.ErrVniContended, "vnis"), connect.CodeAborted, "vni contended"},
		"an unmapped unique":                       {saveChangesError(db.ConstraintUnique, "pools"), connect.CodeInternal, "internal error"},
		"a parent that is still referenced":        {translated(models.ErrNetworkInUse, db.ConstraintReferenced, "networks"), connect.CodeFailedPrecondition, "network is still in use"},
		"a referenced parent without its error":    {saveChangesError(db.ConstraintReferenced, "images"), connect.CodeInternal, "internal error"},
		"an optimistic lock lost":                  {translated(models.ErrConcurrentUpdate, db.ConstraintOptimisticLock, "pools"), connect.CodeAborted, "concurrent update"},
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

func TestMapErrAnswersADomainErrorWithItsCodeAndMessage(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		err  error
		code connect.Code
	}{
		"VolumeAttached":                   {models.ErrVolumeAttached, connect.CodeFailedPrecondition},
		"VolumeAlreadyAttached":            {models.ErrVolumeAlreadyAttached, connect.CodeFailedPrecondition},
		"VolumeNotReady":                   {models.ErrVolumeNotReady, connect.CodeFailedPrecondition},
		"VolumeAttachNeedsStoppedInstance": {models.ErrVolumeAttachNeedsStoppedInstance, connect.CodeFailedPrecondition},
		"VolumeDetachNeedsStoppedInstance": {models.ErrVolumeDetachNeedsStoppedInstance, connect.CodeFailedPrecondition},
		"VolumeNodeOnlyForNodeLocalPools":  {models.ErrVolumeNodeOnlyForNodeLocalPools, connect.CodeInvalidArgument},
		"NoNodeForNodeLocalVolume":         {models.ErrNoNodeForNodeLocalVolume, connect.CodeFailedPrecondition},
		"NodeLocalVolumeNeedsNode":         {models.ErrNodeLocalVolumeNeedsNode, connect.CodeFailedPrecondition},
		"PoolNotReady":                     {models.ErrPoolNotReady, connect.CodeFailedPrecondition},
		"CephVolumeDriverUnimplemented":    {models.ErrCephVolumeDriverUnimplemented, connect.CodeUnimplemented},
		"NoNodeForLocalNetwork":            {models.ErrNoNodeForLocalNetwork, connect.CodeFailedPrecondition},
		"LocalNetworkNeedsNode":            {models.ErrLocalNetworkNeedsNode, connect.CodeFailedPrecondition},
		"NetworkHasInstances":              {models.ErrNetworkHasInstances, connect.CodeFailedPrecondition},
		"DNSModeNotDefaultOnUnmanaged":     {models.ErrDNSModeNotDefaultOnUnmanaged, connect.CodeFailedPrecondition},
		"CustomDNSNeedsSubnet":             {models.ErrCustomDNSNeedsSubnet, connect.CodeFailedPrecondition},
		"VipOnUnmanagedNetwork":            {models.ErrVipOnUnmanagedNetwork, connect.CodeFailedPrecondition},
		"NetworkOnlyForExternalVips":       {models.ErrNetworkOnlyForExternalVips, connect.CodeInvalidArgument},
		"VipAttached":                      {models.ErrVipAttached, connect.CodeFailedPrecondition},
		"ExternalVipNotAttachable":         {models.ErrExternalVipNotAttachable, connect.CodeFailedPrecondition},
		"VipOnContainer":                   {models.ErrVipOnContainer, connect.CodeFailedPrecondition},
		"InstanceNotPlaced":                {models.ErrInstanceNotPlaced, connect.CodeFailedPrecondition},
		"InstanceHasNoAdapterOnVipNetwork": {models.ErrInstanceHasNoAdapterOnVipNetwork, connect.CodeFailedPrecondition},
		"VipHeldByAnotherInstance":         {models.ErrVipHeldByAnotherInstance, connect.CodeFailedPrecondition},
		"SubnetExhausted":                  {models.ErrSubnetExhausted, connect.CodeResourceExhausted},
		"AddressInvalid":                   {models.ErrAddressInvalid, connect.CodeInvalidArgument},
		"AddressOutsideSubnet":             {models.ErrAddressOutsideSubnet, connect.CodeInvalidArgument},
		"AddressIsNetworkAddress":          {models.ErrAddressIsNetworkAddress, connect.CodeInvalidArgument},
		"AddressIsGateway":                 {models.ErrAddressIsGateway, connect.CodeInvalidArgument},
		"AddressIsBroadcast":               {models.ErrAddressIsBroadcast, connect.CodeInvalidArgument},
		"AddressIsVip":                     {models.ErrAddressIsVip, connect.CodeAlreadyExists},
		"AddressInUse":                     {models.ErrAddressInUse, connect.CodeAlreadyExists},
		"ManualAddressMissing":             {models.ErrManualAddressMissing, connect.CodeInvalidArgument},
		"UnmanagedAddressSupplied":         {models.ErrUnmanagedAddressSupplied, connect.CodeInvalidArgument},
		"RequestingInstanceNotOnNetwork":   {models.ErrRequestingInstanceNotOnNetwork, connect.CodeNotFound},
		"InstanceNameNotResolved":          {models.ErrInstanceNameNotResolved, connect.CodeNotFound},
	}

	for description, c := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			mapped := mapErr(fmt.Errorf("handling %q: %w", "some-name", c.err))

			// assert
			var connectErr *connect.Error
			require.True(t, errors.As(mapped, &connectErr))
			assert.Equal(t, c.code, connectErr.Code())
			assert.Equal(t, c.err.Error(), connectErr.Message())
		})
	}
}
