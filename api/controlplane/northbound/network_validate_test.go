package northbound

import (
	"beanstack/api/types"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateNetworkRequestAcceptsAValidRequest(t *testing.T) {
	t.Parallel()

	// arrange
	req := &CreateNetworkRequest{
		Name:      "net",
		Transport: &CreateNetworkRequest_Local{Local: &LocalTransport{}},
		IpamMode:  types.IpamMode_IPAM_MODE_MANUAL,
		DnsMode:   types.DnsMode_DNS_MODE_DEFAULT,
	}

	// act
	err := req.Validate()

	// assert
	assert.NoError(t, err)
}

func TestCreateNetworkRequestRefusesAnInvalidMode(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		req         *CreateNetworkRequest
		field       string
		description string
	}{
		"unspecified ipam mode": {
			req: &CreateNetworkRequest{
				Name:      "net",
				Transport: &CreateNetworkRequest_Local{Local: &LocalTransport{}},
				IpamMode:  types.IpamMode_IPAM_MODE_UNSPECIFIED,
				DnsMode:   types.DnsMode_DNS_MODE_DEFAULT,
			},
			field:       "ipam_mode",
			description: "must be specified",
		},
		"unknown ipam mode": {
			req: &CreateNetworkRequest{
				Name:      "net",
				Transport: &CreateNetworkRequest_Local{Local: &LocalTransport{}},
				IpamMode:  types.IpamMode(99),
				DnsMode:   types.DnsMode_DNS_MODE_DEFAULT,
			},
			field:       "ipam_mode",
			description: "must be a known ipam mode",
		},
		"unspecified dns mode": {
			req: &CreateNetworkRequest{
				Name:      "net",
				Transport: &CreateNetworkRequest_Local{Local: &LocalTransport{}},
				IpamMode:  types.IpamMode_IPAM_MODE_MANUAL,
				DnsMode:   types.DnsMode_DNS_MODE_UNSPECIFIED,
			},
			field:       "dns_mode",
			description: "must be specified",
		},
		"unknown dns mode": {
			req: &CreateNetworkRequest{
				Name:      "net",
				Transport: &CreateNetworkRequest_Local{Local: &LocalTransport{}},
				IpamMode:  types.IpamMode_IPAM_MODE_MANUAL,
				DnsMode:   types.DnsMode(99),
			},
			field:       "dns_mode",
			description: "must be a known dns mode",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			err := test.req.Validate()

			// assert
			require.Error(t, err)
			assert.Equal(t, map[string]string{test.field: test.description}, fieldViolations(t, err))
		})
	}
}

func TestModifyNetworkRequestRefusesAnInvalidDnsMode(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		req         *ModifyNetworkRequest
		description string
	}{
		"unspecified": {
			req:         &ModifyNetworkRequest{Identifier: "network", Dns: &DnsConfig{DnsMode: types.DnsMode_DNS_MODE_UNSPECIFIED}},
			description: "must be specified",
		},
		"unknown": {
			req:         &ModifyNetworkRequest{Identifier: "network", Dns: &DnsConfig{DnsMode: types.DnsMode(99)}},
			description: "must be a known dns mode",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			err := test.req.Validate()

			// assert
			require.Error(t, err)
			assert.Equal(t, map[string]string{"dns.dns_mode": test.description}, fieldViolations(t, err))
		})
	}
}
