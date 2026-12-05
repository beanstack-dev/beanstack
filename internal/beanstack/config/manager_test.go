package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeEndpointStripsOnlyALeadingTcpScheme(t *testing.T) {
	t.Parallel()

	for description, test := range map[string]struct {
		endpoint string
		want     string
	}{
		"strips tcp scheme":                   {"tcp://localhost:4546", "localhost:4546"},
		"leaves bare endpoint untouched":      {"localhost:4546", "localhost:4546"},
		"leaves empty endpoint untouched":     {"", ""},
		"strips only the prefix":              {"tcp://tcp.example.com:4546", "tcp.example.com:4546"},
		"ignores tcp scheme not at the start": {"host-with-tcp://inside:4546", "host-with-tcp://inside:4546"},
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			got := NormalizeEndpoint(test.endpoint)

			// assert
			assert.Equal(t, test.want, got)
		})
	}
}
