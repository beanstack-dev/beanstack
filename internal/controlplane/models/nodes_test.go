package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const gib = uint64(1) << 30

func newTestNode() *Node {
	return NewNode("machine", []byte("fingerprint"), "10.255.0.1", 4547, 4548, "default", "x86_64", 4, 8*gib, 100*gib)
}

func TestReserveAddsTheResourcesToTheReservedOnes(t *testing.T) {
	t.Parallel()

	// arrange
	node := newTestNode()

	// act
	err := node.Reserve(2, gib, 10*gib)

	// assert
	require.NoError(t, err)
	assert.Equal(t, uint32(2), node.GetCPUCountReserved())
	assert.Equal(t, gib, node.GetRAMBytesReserved())
	assert.Equal(t, 10*gib, node.GetDiskBytesReserved())
}

func TestReserveCountsWhatIsAlreadyReserved(t *testing.T) {
	t.Parallel()

	// arrange
	node := newTestNode()
	require.NoError(t, node.Reserve(1, gib, 10*gib))

	// act
	err := node.Reserve(2, 2*gib, 20*gib)

	// assert
	require.NoError(t, err)
	assert.Equal(t, uint32(3), node.GetCPUCountReserved())
	assert.Equal(t, 3*gib, node.GetRAMBytesReserved())
	assert.Equal(t, 30*gib, node.GetDiskBytesReserved())
}

func TestReserveFillsTheNodeExactly(t *testing.T) {
	t.Parallel()

	// arrange
	node := newTestNode()

	// act
	err := node.Reserve(4, 8*gib, 100*gib)

	// assert
	require.NoError(t, err)
	assert.Equal(t, uint32(4), node.GetCPUCountReserved())
}

func TestReserveRefusesWhatDoesNotFitAndReservesNothing(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		cpuCount  uint32
		ramBytes  uint64
		diskBytes uint64
	}{
		"more cpus than the node has": {cpuCount: 5, ramBytes: gib, diskBytes: gib},
		"more cpus than are left":     {cpuCount: 2, ramBytes: gib, diskBytes: gib},
		"more memory than is left":    {cpuCount: 1, ramBytes: 8 * gib, diskBytes: gib},
		"more disk than is left":      {cpuCount: 1, ramBytes: gib, diskBytes: 100 * gib},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			node := newTestNode()
			require.NoError(t, node.Reserve(3, gib, gib))

			// act
			err := node.Reserve(c.cpuCount, c.ramBytes, c.diskBytes)

			// assert
			require.ErrorIs(t, err, ErrInsufficientCapacity)
			assert.Equal(t, uint32(3), node.GetCPUCountReserved())
			assert.Equal(t, gib, node.GetRAMBytesReserved())
			assert.Equal(t, gib, node.GetDiskBytesReserved())
		})
	}
}
