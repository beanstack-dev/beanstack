package management

import (
	protoTypes "beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"context"
	"fmt"

	"github.com/google/uuid"
)

func resolveNetwork(ctx context.Context, dbContext db.Context, networkInfo *protoTypes.VmNetworkInfo) (*repositories.Network, error) {
	networkID, err := uuid.Parse(networkInfo.GetNetworkId())
	if err != nil {
		return nil, fmt.Errorf("parsing network id %q: %w", networkInfo.GetNetworkId(), err)
	}

	network, err := dbContext.Networks().FirstOrNil(ctx, repositories.NewNetworkFilter().WithID(networkID))
	if err != nil {
		return nil, fmt.Errorf("getting network %s from database: %w", networkID, err)
	}

	if network != nil {
		if networkInfo.GetConfigVersion() < network.GetConfigVersion() {
			return network, nil
		}

		dnsMode, err := dnsModeFromWire(networkInfo.GetDnsMode())
		if err != nil {
			return nil, err
		}

		network.SetDNSMode(dnsMode)
		network.SetDNSNameservers(networkInfo.GetDnsNameservers())
		network.SetConfigVersion(networkInfo.GetConfigVersion())
		dbContext.Networks().Update(network)

		return network, nil
	}

	details, err := networkDetailsFromWire(networkInfo)
	if err != nil {
		return nil, err
	}

	ipamMode, err := ipamModeFromWire(networkInfo.GetIpamMode())
	if err != nil {
		return nil, err
	}

	dnsMode, err := dnsModeFromWire(networkInfo.GetDnsMode())
	if err != nil {
		return nil, err
	}

	network = repositories.NewNetwork(networkID, details, networkInfo.GetNatEnabled(), networkInfo.GetSubnet(), ipamMode, dnsMode, networkInfo.GetDnsNameservers(), networkInfo.GetConfigVersion())
	dbContext.Networks().Insert(network)

	return network, nil
}
