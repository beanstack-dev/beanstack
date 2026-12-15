package northbound

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/shared/interceptors"
	"context"
	"errors"

	"connectrpc.com/connect"
)

type errorInterceptor struct{}

func (errorInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, request connect.AnyRequest) (connect.AnyResponse, error) {
		response, err := next(ctx, request)

		return response, mapErr(err)
	}
}

func (errorInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (errorInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		err := next(ctx, conn)

		return mapErr(err)
	}
}

func mapErr(err error) error {
	switch {
	case err == nil:
		return nil

	case isHandlerConnectError(err):
		return err

	case errors.Is(err, models.ErrInstanceReconciliationStateNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("instance reconciliation state not found"))

	case errors.Is(err, models.ErrInstanceNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("instance not found"))

	case errors.Is(err, models.ErrNetworkAdapterNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("network adapter not found"))

	case errors.Is(err, models.ErrNetworkNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("network not found"))

	case errors.Is(err, models.ErrNodeNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("node not found"))

	case errors.Is(err, models.ErrPoolNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("pool not found"))

	case errors.Is(err, models.ErrImageNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("image not found"))

	case errors.Is(err, models.ErrVipNotFound):
		return connect.NewError(connect.CodeNotFound, models.ErrVipNotFound)

	case errors.Is(err, models.ErrIPAddressNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("ip address not found"))

	case errors.Is(err, models.ErrJoinedNodeNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("joined node not found"))

	case errors.Is(err, models.ErrInsufficientCapacity):
		return connect.NewError(connect.CodeResourceExhausted, errors.New("no node with sufficient capacity"))

	case errors.Is(err, models.ErrVniNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("VNI not found"))

	case errors.Is(err, models.ErrVolumeNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("volume not found"))

	case errors.Is(err, models.ErrPoolNameTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrPoolNameTaken)

	case errors.Is(err, models.ErrPoolIDTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrPoolIDTaken)

	case errors.Is(err, models.ErrVolumeNameTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrVolumeNameTaken)

	case errors.Is(err, models.ErrNetworkNameTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrNetworkNameTaken)

	case errors.Is(err, models.ErrNetworkIDTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrNetworkIDTaken)

	case errors.Is(err, models.ErrInstanceNameTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrInstanceNameTaken)

	case errors.Is(err, models.ErrImageNameTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrImageNameTaken)

	case errors.Is(err, models.ErrVipNameTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrVipNameTaken)

	case errors.Is(err, models.ErrExternalVipAddressTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrExternalVipAddressTaken)

	case errors.Is(err, models.ErrNodeMachineIDTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrNodeMachineIDTaken)

	case errors.Is(err, models.ErrNodeAddressTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrNodeAddressTaken)

	case errors.Is(err, models.ErrIPAddressContended):
		return connect.NewError(connect.CodeAborted, models.ErrIPAddressContended)

	case errors.Is(err, models.ErrVniContended):
		return connect.NewError(connect.CodeAborted, models.ErrVniContended)

	case errors.Is(err, models.ErrVolumeAttached):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrVolumeAttached)

	case errors.Is(err, models.ErrVolumeAlreadyAttached):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrVolumeAlreadyAttached)

	case errors.Is(err, models.ErrVolumeNotReady):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrVolumeNotReady)

	case errors.Is(err, models.ErrVolumeAttachNeedsStoppedInstance):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrVolumeAttachNeedsStoppedInstance)

	case errors.Is(err, models.ErrVolumeDetachNeedsStoppedInstance):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrVolumeDetachNeedsStoppedInstance)

	case errors.Is(err, models.ErrVolumeNodeOnlyForNodeLocalPools):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrVolumeNodeOnlyForNodeLocalPools)

	case errors.Is(err, models.ErrNoNodeForNodeLocalVolume):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrNoNodeForNodeLocalVolume)

	case errors.Is(err, models.ErrNodeLocalVolumeNeedsNode):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrNodeLocalVolumeNeedsNode)

	case errors.Is(err, models.ErrPoolNotReady):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrPoolNotReady)

	case errors.Is(err, models.ErrCephVolumeDriverUnimplemented):
		return connect.NewError(connect.CodeUnimplemented, models.ErrCephVolumeDriverUnimplemented)

	case errors.Is(err, models.ErrNoNodeForLocalNetwork):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrNoNodeForLocalNetwork)

	case errors.Is(err, models.ErrLocalNetworkNeedsNode):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrLocalNetworkNeedsNode)

	case errors.Is(err, models.ErrNetworkHasInstances):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrNetworkHasInstances)

	case errors.Is(err, models.ErrDNSModeNotDefaultOnUnmanaged):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrDNSModeNotDefaultOnUnmanaged)

	case errors.Is(err, models.ErrCustomDNSNeedsSubnet):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrCustomDNSNeedsSubnet)

	case errors.Is(err, models.ErrVipOnUnmanagedNetwork):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrVipOnUnmanagedNetwork)

	case errors.Is(err, models.ErrNetworkOnlyForExternalVips):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrNetworkOnlyForExternalVips)

	case errors.Is(err, models.ErrVipAttached):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrVipAttached)

	case errors.Is(err, models.ErrExternalVipNotAttachable):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrExternalVipNotAttachable)

	case errors.Is(err, models.ErrVipOnContainer):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrVipOnContainer)

	case errors.Is(err, models.ErrInstanceNotPlaced):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrInstanceNotPlaced)

	case errors.Is(err, models.ErrInstanceHasNoAdapterOnVipNetwork):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrInstanceHasNoAdapterOnVipNetwork)

	case errors.Is(err, models.ErrVipHeldByAnotherInstance):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrVipHeldByAnotherInstance)

	case errors.Is(err, models.ErrSubnetExhausted):
		return connect.NewError(connect.CodeResourceExhausted, models.ErrSubnetExhausted)

	case errors.Is(err, models.ErrAddressInvalid):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrAddressInvalid)

	case errors.Is(err, models.ErrAddressOutsideSubnet):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrAddressOutsideSubnet)

	case errors.Is(err, models.ErrAddressIsNetworkAddress):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrAddressIsNetworkAddress)

	case errors.Is(err, models.ErrAddressIsGateway):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrAddressIsGateway)

	case errors.Is(err, models.ErrAddressIsBroadcast):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrAddressIsBroadcast)

	case errors.Is(err, models.ErrAddressIsVip):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrAddressIsVip)

	case errors.Is(err, models.ErrAddressInUse):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrAddressInUse)

	case errors.Is(err, models.ErrManualAddressMissing):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrManualAddressMissing)

	case errors.Is(err, models.ErrUnmanagedAddressSupplied):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrUnmanagedAddressSupplied)

	case errors.Is(err, models.ErrRequestingInstanceNotOnNetwork):
		return connect.NewError(connect.CodeNotFound, models.ErrRequestingInstanceNotOnNetwork)

	case errors.Is(err, models.ErrInstanceNameNotResolved):
		return connect.NewError(connect.CodeNotFound, models.ErrInstanceNameNotResolved)

	case errors.Is(err, models.ErrConcurrentUpdate):
		return connect.NewError(connect.CodeAborted, models.ErrConcurrentUpdate)

	case errors.Is(err, models.ErrNodeInUse):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrNodeInUse)

	case errors.Is(err, models.ErrInstanceInUse):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrInstanceInUse)

	case errors.Is(err, models.ErrNetworkInUse):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrNetworkInUse)

	case errors.Is(err, models.ErrNetworkAdapterInUse):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrNetworkAdapterInUse)

	case errors.Is(err, models.ErrPoolInUse):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrPoolInUse)

	case errors.Is(err, models.ErrPoolHasVolumes):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrPoolHasVolumes)

	case errors.Is(err, models.ErrBlockVolumeOnContainer):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrBlockVolumeOnContainer)

	case errors.Is(err, models.ErrFilesystemVolumeOnVM):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrFilesystemVolumeOnVM)

	case errors.Is(err, models.ErrVolumeDestinationNotAllowed):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrVolumeDestinationNotAllowed)

	case errors.Is(err, models.ErrVolumeDestinationRequired):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrVolumeDestinationRequired)

	case errors.Is(err, models.ErrVolumeOnDifferentNode):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrVolumeOnDifferentNode)

	case errors.Is(err, models.ErrNetworkNodeOnlyForLocalTransport):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrNetworkNodeOnlyForLocalTransport)

	case errors.Is(err, models.ErrNoSubnetToAllocateFrom):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrNoSubnetToAllocateFrom)

	case errors.Is(err, models.ErrConflictingNodePins):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrConflictingNodePins)

	case errors.Is(err, models.ErrNetworkListedTwice):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrNetworkListedTwice)

	case errors.Is(err, models.ErrImageSourceInvalid):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrImageSourceInvalid)

	case errors.Is(err, models.ErrImageSourceUnavailable):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrImageSourceUnavailable)

	case errors.Is(err, models.ErrImageSizeMismatch):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrImageSizeMismatch)

	case errors.Is(err, models.ErrImageHashMismatch):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrImageHashMismatch)

	case errors.Is(err, models.ErrImageTypeNotFromOci):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrImageTypeNotFromOci)

	case errors.Is(err, models.ErrInstanceNotStopped):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrInstanceNotStopped)

	case errors.Is(err, models.ErrNodeUnreachable):
		return connect.NewError(connect.CodeUnavailable, models.ErrNodeUnreachable)

	default:
		return interceptors.InternalError(err)
	}
}

func isHandlerConnectError(err error) bool {
	_, ok := err.(*connect.Error) //nolint:errorlint // only a connect error the handler returned itself passes on, a wrapped one came from another service
	return ok
}
