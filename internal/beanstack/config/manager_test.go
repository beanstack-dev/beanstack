package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeEndpoint(t *testing.T) {
	testCases := []struct {
		name     string
		endpoint string
		expected string
	}{
		{
			name:     "strips tcp scheme",
			endpoint: "tcp://localhost:4546",
			expected: "localhost:4546",
		},
		{
			name:     "leaves bare endpoint untouched",
			endpoint: "localhost:4546",
			expected: "localhost:4546",
		},
		{
			name:     "leaves empty endpoint untouched",
			endpoint: "",
			expected: "",
		},
		{
			name:     "strips only the prefix",
			endpoint: "tcp://tcp.example.com:4546",
			expected: "tcp.example.com:4546",
		},
		{
			name:     "ignores tcp scheme not at the start",
			endpoint: "host-with-tcp://inside:4546",
			expected: "host-with-tcp://inside:4546",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			actual := NormalizeEndpoint(testCase.endpoint)
			assert.Equal(t, testCase.expected, actual)
		})
	}
}
