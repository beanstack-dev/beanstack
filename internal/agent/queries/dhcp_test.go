package queries

import (
	"beanstack/internal/agent/models"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testNetwork(subnet string, ipamMode models.IpamMode, natEnabled bool, dnsMode models.DNSMode, nameservers []string) *models.Network {
	return models.NewNetwork(uuid.New(), models.NewVlanDetails(100), natEnabled, subnet, ipamMode, dnsMode, nameservers, 1)
}

func testVMAdapter(fixedAddresses ...string) *models.NetworkAdapter {
	return models.NewVMNetworkAdapter(uuid.New(), uuid.New(), uuid.New(), "key", "02:00:00:00:00:01", fixedAddresses, nil, 1)
}

func testContainerAdapter(fixedAddresses ...string) *models.NetworkAdapter {
	return models.NewContainerNetworkAdapter(uuid.New(), uuid.New(), uuid.New(), "key", "02:00:00:00:00:01", fixedAddresses, nil, 1)
}

func TestLeaseOfAnswersWithTheFirstFixedAddressTheGatewayAndTheRouter(t *testing.T) {
	t.Parallel()

	// arrange
	network := testNetwork("10.1.0.77/24", models.IpamModeAuto, true, models.DNSModeDefault, nil)
	adapter := testVMAdapter("10.1.0.5", "10.1.0.6")

	// act
	lease, err := leaseOf(adapter, network)

	// assert
	require.NoError(t, err)
	assert.Equal(t, &Lease{
		Address:       "10.1.0.5",
		PrefixLength:  24,
		Router:        "10.1.0.1",
		ServerAddress: "10.1.0.1",
	}, lease)
}

func TestLeaseOfAnswersWithoutARouterWhenTheNetworkDoesNotNat(t *testing.T) {
	t.Parallel()

	// arrange
	network := testNetwork("10.1.0.0/24", models.IpamModeAuto, false, models.DNSModeDefault, nil)

	// act
	lease, err := leaseOf(testVMAdapter("10.1.0.5"), network)

	// assert
	require.NoError(t, err)
	assert.Empty(t, lease.Router)
	assert.Equal(t, "10.1.0.1", lease.ServerAddress)
}

func TestLeaseOfAnswersWithTheNameserversOfACustomNetwork(t *testing.T) {
	t.Parallel()

	// arrange
	network := testNetwork("10.1.0.0/24", models.IpamModeAuto, false, models.DNSModeCustom, []string{"10.1.0.2", "10.1.0.3"})

	// act
	lease, err := leaseOf(testVMAdapter("10.1.0.5"), network)

	// assert
	require.NoError(t, err)
	assert.Equal(t, []string{"10.1.0.2", "10.1.0.3"}, lease.Nameservers)
}

func TestLeaseOfAnswersWithNoLeaseWhenThereIsNothingToLease(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		network *models.Network
		adapter *models.NetworkAdapter
	}{
		"the network is unmanaged":         {testNetwork("10.1.0.0/24", models.IpamModeUnmanaged, false, models.DNSModeDefault, nil), testVMAdapter("10.1.0.5")},
		"the network has no subnet":        {testNetwork("", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter("10.1.0.5")},
		"the adapter has no fixed address": {testNetwork("10.1.0.0/24", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter()},
		"the subnet is ipv6":               {testNetwork("fd00::/64", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter("10.1.0.5")},
		"the first fixed address is ipv6":  {testNetwork("10.1.0.0/24", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter("fd00::5")},
	}

	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			lease, err := leaseOf(testCase.adapter, testCase.network)

			// assert
			require.NoError(t, err)
			assert.Nil(t, lease)
		})
	}
}

func TestLeaseOfRefusesWhatItCannotParse(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		network *models.Network
		adapter *models.NetworkAdapter
	}{
		"the subnet":                     {testNetwork("not a subnet", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter("10.1.0.5")},
		"the address":                    {testNetwork("10.1.0.0/24", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter("not an address")},
		"a nameserver":                   {testNetwork("10.1.0.0/24", models.IpamModeAuto, false, models.DNSModeCustom, []string{"not an address"}), testVMAdapter("10.1.0.5")},
		"a nameserver that is not ipv4":  {testNetwork("10.1.0.0/24", models.IpamModeAuto, false, models.DNSModeCustom, []string{"fd00::2"}), testVMAdapter("10.1.0.5")},
		"a dns mode that does not exist": {testNetwork("10.1.0.0/24", models.IpamModeAuto, false, models.DNSMode("other"), nil), testVMAdapter("10.1.0.5")},
	}

	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			lease, err := leaseOf(testCase.adapter, testCase.network)

			// assert
			require.Error(t, err)
			assert.Nil(t, lease)
		})
	}
}

func TestLease6OfAnswersWithTheFirstFixedAddressAndThePrefixLength(t *testing.T) {
	t.Parallel()

	// arrange
	network := testNetwork("fd00:1::/64", models.IpamModeAuto, false, models.DNSModeDefault, nil)

	// act
	lease, err := lease6Of(testVMAdapter("fd00:1::5"), network)

	// assert
	require.NoError(t, err)
	assert.Equal(t, &Lease6{Address: "fd00:1::5", PrefixLength: 64}, lease)
}

func TestLease6OfAnswersWithNoLeaseWhenThereIsNothingToLease(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		network *models.Network
		adapter *models.NetworkAdapter
	}{
		"the network is unmanaged":         {testNetwork("fd00:1::/64", models.IpamModeUnmanaged, false, models.DNSModeDefault, nil), testVMAdapter("fd00:1::5")},
		"the network has no subnet":        {testNetwork("", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter("fd00:1::5")},
		"the subnet is ipv4":               {testNetwork("10.1.0.0/24", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter("fd00:1::5")},
		"the adapter has no fixed address": {testNetwork("fd00:1::/64", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter()},
		"the first fixed address is ipv4":  {testNetwork("fd00:1::/64", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter("10.1.0.5")},
	}

	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			lease, err := lease6Of(testCase.adapter, testCase.network)

			// assert
			require.NoError(t, err)
			assert.Nil(t, lease)
		})
	}
}

func TestLease6OfRefusesWhatItCannotParse(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		network *models.Network
		adapter *models.NetworkAdapter
	}{
		"the subnet":  {testNetwork("not a subnet", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter("fd00:1::5")},
		"the address": {testNetwork("fd00:1::/64", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter("not an address")},
	}

	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			lease, err := lease6Of(testCase.adapter, testCase.network)

			// assert
			require.Error(t, err)
			assert.Nil(t, lease)
		})
	}
}

func TestRouterOfAnswersWithTheRouterOfTheNetworkSegment(t *testing.T) {
	t.Parallel()

	// arrange
	network := testNetwork("fd00:1::7/64", models.IpamModeAuto, true, models.DNSModeDefault, nil)
	adapter := testVMAdapter("fd00:1::5")

	// act
	router, err := routerOf(42, adapter, network)

	// assert
	require.NoError(t, err)
	assert.Equal(t, &Router6{
		InterfaceIndex:   42,
		MACAddress:       "02:00:00:00:00:01",
		Prefix:           "fd00:1::/64",
		NATEnabled:       true,
		RouterMACAddress: "02:be:ef:00:00:64",
	}, router)
}

func TestRouterOfAnswersWithNoRouterWhenNothingIsAdvertised(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		network *models.Network
		adapter *models.NetworkAdapter
	}{
		"the adapter belongs to a container": {testNetwork("fd00:1::/64", models.IpamModeAuto, false, models.DNSModeDefault, nil), testContainerAdapter("fd00:1::5")},
		"the network is unmanaged":           {testNetwork("fd00:1::/64", models.IpamModeUnmanaged, false, models.DNSModeDefault, nil), testVMAdapter("fd00:1::5")},
		"the network has no subnet":          {testNetwork("", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter("fd00:1::5")},
		"the subnet is ipv4":                 {testNetwork("10.1.0.0/24", models.IpamModeAuto, false, models.DNSModeDefault, nil), testVMAdapter("10.1.0.5")},
	}

	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			router, err := routerOf(42, testCase.adapter, testCase.network)

			// assert
			require.NoError(t, err)
			assert.Nil(t, router)
		})
	}
}

func TestRouterOfRefusesASubnetItCannotParse(t *testing.T) {
	t.Parallel()

	// arrange
	network := testNetwork("not a subnet", models.IpamModeAuto, false, models.DNSModeDefault, nil)

	// act
	router, err := routerOf(42, testVMAdapter("fd00:1::5"), network)

	// assert
	require.Error(t, err)
	assert.Nil(t, router)
}
