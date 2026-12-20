package commands

import (
	"beanstack/api/controlplane/southbound"
	"beanstack/api/controlplane/southbound/southboundconnect"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/node"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
)

var ErrInstanceIdentityNotVerified = errors.New("instance identity verification failed")

type ClaimVipCommand struct {
	InterfaceIndex uint32
	SerialNumber   string
	Identifier     string
}

type ClaimVipResult struct {
	Taken   bool
	Address string
}

type ClaimVipHandler struct {
	dbFactory         db.Factory
	nodeConfig        node.Config
	tlsConfigProvider tlsConfig.Provider
}

func NewClaimVipHandler(dbFactory db.Factory, nodeConfig node.Config, tlsConfigProvider tlsConfig.Provider) *ClaimVipHandler {
	return &ClaimVipHandler{
		dbFactory:         dbFactory,
		nodeConfig:        nodeConfig,
		tlsConfigProvider: tlsConfigProvider,
	}
}

func (h *ClaimVipHandler) Handle(ctx context.Context, command ClaimVipCommand) (ClaimVipResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return ClaimVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := services.ResolveInstanceIdentity(ctx, dbContext, command.InterfaceIndex)
	if err != nil {
		logging.FromContext(ctx).Infof("refusing claim on interface %d: %s", command.InterfaceIndex, err)
		return ClaimVipResult{}, ErrInstanceIdentityNotVerified
	}

	err = instance.VerifySerialNumber(command.SerialNumber)
	if err != nil {
		logging.FromContext(ctx).Infof("refusing claim by instance %s: %s", instance.ID, err)
		return ClaimVipResult{}, ErrInstanceIdentityNotVerified
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instance.ID, "vip", command.Identifier))

	conn, err := network.NewConnectConn(h.nodeConfig.ControlPlaneAddress, h.tlsConfigProvider.ClientConfig(""))
	if err != nil {
		return ClaimVipResult{}, fmt.Errorf("creating control plane client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := southboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	claimed, err := client.ClaimVip(ctx, connect.NewRequest(&southbound.ClaimVipRequest{
		RequestingInstanceId: instance.ID.String(),
		Identifier:           command.Identifier,
	}))
	if err != nil {
		logging.FromContext(ctx).Infof("claiming vip via control plane: %s", err)
		return ClaimVipResult{}, err
	}

	return ClaimVipResult{
		Taken:   claimed.Msg.GetTaken(),
		Address: claimed.Msg.GetAddress(),
	}, nil
}
