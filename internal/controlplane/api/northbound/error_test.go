package northbound

import (
	"beanstack/internal/controlplane/models"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func databaseError(table string) error {
	return fmt.Errorf("UNIQUE constraint failed: %s.name in %q", table, "INSERT INTO "+table+" (id, name) VALUES (?, ?)")
}

func TestMapErrAnswersAClientMessageWithoutSQL(t *testing.T) {
	t.Parallel()

	translated := func(domain error, table string) error {
		return fmt.Errorf("%w: %w", domain, databaseError(table))
	}

	cases := map[string]struct {
		err     error
		code    connect.Code
		message string
	}{
		"a pool name that is taken":                {translated(models.ErrPoolNameTaken, "pools"), connect.CodeAlreadyExists, "a pool with this name already exists"},
		"a volume name that is taken":              {translated(models.ErrVolumeNameTaken, "volumes"), connect.CodeAlreadyExists, "a volume with this name already exists"},
		"a network name that is taken":             {translated(models.ErrNetworkNameTaken, "networks"), connect.CodeAlreadyExists, "a network with this name already exists"},
		"an instance name that is taken":           {translated(models.ErrInstanceNameTaken, "instances"), connect.CodeAlreadyExists, "an instance with this name already exists"},
		"an image name that is taken":              {translated(models.ErrImageNameTaken, "images"), connect.CodeAlreadyExists, "an image of this type with this name already exists"},
		"a vip name that is taken":                 {translated(models.ErrVipNameTaken, "ip_addresses"), connect.CodeAlreadyExists, "a vip with this name already exists"},
		"an external vip address that is taken":    {translated(models.ErrExternalVipAddressTaken, "ip_addresses"), connect.CodeAlreadyExists, "an external vip with this address already exists"},
		"a node machine id that has joined":        {translated(models.ErrNodeMachineIDTaken, "nodes"), connect.CodeAlreadyExists, "a node with this machine id has already joined"},
		"a node address that has joined":           {translated(models.ErrNodeAddressTaken, "nodes"), connect.CodeAlreadyExists, "a node with this address has already joined"},
		"an address lost to a parallel allocation": {translated(models.ErrIPAddressContended, "ip_addresses"), connect.CodeAborted, "address contended"},
		"a vni lost to a parallel allocation":      {translated(models.ErrVniContended, "vnis"), connect.CodeAborted, "vni contended"},
		"a database error without a domain error":  {databaseError("pools"), connect.CodeInternal, "internal error"},
		"a parent that is still referenced":        {translated(models.ErrNetworkInUse, "networks"), connect.CodeFailedPrecondition, "network is still in use"},
		"an optimistic lock lost":                  {translated(models.ErrConcurrentUpdate, "pools"), connect.CodeAborted, "concurrent update"},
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
	cause := databaseError("pools")

	// act
	mapped := mapErr(cause)

	// assert
	assert.ErrorIs(t, mapped, cause)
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
		"NetworkListedTwice":               {models.ErrNetworkListedTwice, connect.CodeInvalidArgument},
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
		"PoolHasVolumes":                   {models.ErrPoolHasVolumes, connect.CodeFailedPrecondition},
		"BlockVolumeOnContainer":           {models.ErrBlockVolumeOnContainer, connect.CodeFailedPrecondition},
		"FilesystemVolumeOnVM":             {models.ErrFilesystemVolumeOnVM, connect.CodeFailedPrecondition},
		"VolumeDestinationNotAllowed":      {models.ErrVolumeDestinationNotAllowed, connect.CodeInvalidArgument},
		"VolumeDestinationRequired":        {models.ErrVolumeDestinationRequired, connect.CodeInvalidArgument},
		"VolumeOnDifferentNode":            {models.ErrVolumeOnDifferentNode, connect.CodeFailedPrecondition},
		"NetworkNodeOnlyForLocalTransport": {models.ErrNetworkNodeOnlyForLocalTransport, connect.CodeInvalidArgument},
		"NoSubnetToAllocateFrom":           {models.ErrNoSubnetToAllocateFrom, connect.CodeInvalidArgument},
		"ConflictingNodePins":              {models.ErrConflictingNodePins, connect.CodeFailedPrecondition},
		"ImageSourceInvalid":               {models.ErrImageSourceInvalid, connect.CodeInvalidArgument},
		"ImageSourceUnavailable":           {models.ErrImageSourceUnavailable, connect.CodeFailedPrecondition},
		"ImageSizeMismatch":                {models.ErrImageSizeMismatch, connect.CodeInvalidArgument},
		"ImageHashMismatch":                {models.ErrImageHashMismatch, connect.CodeInvalidArgument},
		"ImageTypeNotFromOci":              {models.ErrImageTypeNotFromOci, connect.CodeInvalidArgument},
		"InstanceNotStopped":               {models.ErrInstanceNotStopped, connect.CodeFailedPrecondition},
		"NodeUnreachable":                  {models.ErrNodeUnreachable, connect.CodeUnavailable},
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

func TestMapErrAnswersAnErrorItDoesNotKnowAsInternal(t *testing.T) {
	t.Parallel()

	// arrange
	cause := errors.New("unknown pool scope: sideways")

	// act
	mapped := mapErr(cause)

	// assert
	var connectErr *connect.Error
	require.True(t, errors.As(mapped, &connectErr))
	assert.Equal(t, connect.CodeInternal, connectErr.Code())
	assert.Equal(t, "internal error", connectErr.Message())
}

func TestMapErrPassesOnAConnectErrorTheHandlerReturnedItself(t *testing.T) {
	t.Parallel()

	// arrange
	handlerError := connect.NewError(connect.CodeUnimplemented, errors.New("modifying an instance is not supported yet"))

	// act
	mapped := mapErr(handlerError)

	// assert
	assert.Equal(t, handlerError, mapped)
}

func TestMapErrAnswersAWrappedConnectErrorFromAnotherServiceAsInternal(t *testing.T) {
	t.Parallel()

	// arrange
	agentError := fmt.Errorf("calling agent to start instance: %w", connect.NewError(connect.CodeNotFound, errors.New("vm not found")))

	// act
	mapped := mapErr(agentError)

	// assert
	var connectErr *connect.Error
	require.True(t, errors.As(mapped, &connectErr))
	assert.Equal(t, connect.CodeInternal, connectErr.Code())
	assert.Equal(t, "internal error", connectErr.Message())
}

func TestMapErrAnswersNoErrorWithNoError(t *testing.T) {
	t.Parallel()

	// act
	mapped := mapErr(nil)

	// assert
	assert.NoError(t, mapped)
}
