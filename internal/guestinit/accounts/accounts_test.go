package accounts

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseIdAcceptsThe32BitRange(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		value    string
		expected uint32
	}{
		"root":              {value: "0", expected: 0},
		"an ordinary user":  {value: "1000", expected: 1000},
		"the largest value": {value: "4294967295", expected: math.MaxUint32},
	}

	for description, c := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			id, err := ParseId(c.value)

			// assert
			require.NoError(t, err)
			assert.Equal(t, c.expected, id)
		})
	}
}

func TestParseIdRefusesValuesOutsideThe32BitRange(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"a negative id":       "-1",
		"an id beyond 32 bit": "4294967296",
		"a name":              "nobody",
	}

	for description, value := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			_, err := ParseId(value)

			// assert
			assert.Error(t, err)
		})
	}
}
