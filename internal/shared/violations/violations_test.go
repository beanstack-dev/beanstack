package violations

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestErrIsNilWithoutViolations(t *testing.T) {
	t.Parallel()

	// arrange
	var v List

	// act
	err := v.Err()

	// assert
	assert.NoError(t, err)
}

func TestErrCarriesTheFieldViolations(t *testing.T) {
	t.Parallel()

	// arrange
	var v List
	v.Add("name", "must not be empty")

	// act
	err := v.Err()

	// assert
	var violationsErr *Error
	require.ErrorAs(t, err, &violationsErr)
	assert.Equal(t, "invalid request: name: must not be empty", err.Error())
	require.Len(t, violationsErr.BadRequest().GetFieldViolations(), 1)
	assert.Equal(t, "name", violationsErr.BadRequest().GetFieldViolations()[0].GetField())
	assert.Equal(t, "must not be empty", violationsErr.BadRequest().GetFieldViolations()[0].GetDescription())
}

func TestRequireChecksAddAViolationForEachBadValue(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		check       func(v *List)
		field       string
		description string
	}{
		"an empty string":            {func(v *List) { v.RequireNotEmpty("image", "") }, "image", "must not be empty"},
		"an empty uuid":              {func(v *List) { v.RequireUUID("vm_id", "") }, "vm_id", "must not be empty"},
		"a uuid that is not one":     {func(v *List) { v.RequireUUID("vm_id", "not-a-uuid") }, "vm_id", "must be a valid uuid"},
		"a zero count":               {func(v *List) { v.RequirePositive("cpu_cores", 0) }, "cpu_cores", "must be greater than 0"},
		"an unspecified enum":        {func(v *List) { v.RequireSpecifiedEnum("mode", 0, map[int32]string{1: "A"}) }, "mode", "must be specified"},
		"an unknown enum":            {func(v *List) { v.RequireSpecifiedEnum("mode", 7, map[int32]string{1: "A"}) }, "mode", "must be a known value"},
		"an address that is no ip":   {func(v *List) { v.RequireIPAddresses("fixed_addresses", []string{"10.0.0.1", "nope"}) }, "fixed_addresses[1]", "must be an ip address"},
		"a prefix that is no cidr":   {func(v *List) { v.RequirePrefixIfSet("subnet", "10.0.0.1") }, "subnet", "must be a prefix like 10.0.0.0/24"},
		"an empty mac address":       {func(v *List) { v.RequireMACAddress("mac_address", "") }, "mac_address", "must not be empty"},
		"a mac address that is none": {func(v *List) { v.RequireMACAddress("mac_address", "xyz") }, "mac_address", "must be a mac address"},
	}

	for description, c := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// arrange
			var v List

			// act
			c.check(&v)

			// assert
			var violationsErr *Error
			require.ErrorAs(t, v.Err(), &violationsErr)
			require.Len(t, violationsErr.BadRequest().GetFieldViolations(), 1)
			assert.Equal(t, c.field, violationsErr.BadRequest().GetFieldViolations()[0].GetField())
			assert.Equal(t, c.description, violationsErr.BadRequest().GetFieldViolations()[0].GetDescription())
		})
	}
}

func TestRequireChecksAcceptGoodValues(t *testing.T) {
	t.Parallel()

	// arrange
	var v List

	// act
	v.RequireNotEmpty("image", "debian")
	v.RequireUUID("vm_id", "00000000-0000-4000-8000-000000000001")
	v.RequirePositive("cpu_cores", 2)
	v.RequireSpecifiedEnum("mode", 1, map[int32]string{1: "A"})
	v.RequireIPAddresses("fixed_addresses", []string{"10.0.0.1", "fd00::1"})
	v.RequirePrefixIfSet("subnet", "")
	v.RequirePrefixIfSet("subnet", "10.0.0.0/24")
	v.RequireMACAddress("mac_address", "02:00:00:00:00:01")

	// assert
	assert.NoError(t, v.Err())
}

func TestAddNestedPrefixesTheFieldsOfANestedError(t *testing.T) {
	t.Parallel()

	// arrange
	var inner List
	inner.RequireUUID("network_id", "")

	var v List

	// act
	v.AddNested("networks[0]", inner.Err())

	// assert
	var violationsErr *Error
	require.ErrorAs(t, v.Err(), &violationsErr)
	assert.Equal(t, "networks[0].network_id", violationsErr.BadRequest().GetFieldViolations()[0].GetField())
}
