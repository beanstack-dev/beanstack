package sshd

import (
	"math"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExitStatusOfReportsTheProcessExitCode(t *testing.T) {
	t.Parallel()

	// arrange
	command := exec.Command("/bin/sh", "-c", "exit 3")

	// act
	status := exitStatusOf(command.Run())

	// assert
	assert.Equal(t, 3, status)
}

func TestExitStatusOfReportsASignalledProcessAs128PlusTheSignal(t *testing.T) {
	t.Parallel()

	// arrange
	command := exec.Command("/bin/sh", "-c", "kill -9 $$")

	// act
	status := exitStatusOf(command.Run())

	// assert
	assert.Equal(t, 137, status)
}

func TestClampToUint16(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		value    uint32
		expected uint16
	}{
		"a size that fits is kept":           {value: 80, expected: 80},
		"the largest size that fits is kept": {value: math.MaxUint16, expected: math.MaxUint16},
		"a larger size is clamped":           {value: 70000, expected: math.MaxUint16},
	}

	for description, c := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			clamped := clampToUint16(c.value)

			// assert
			assert.Equal(t, c.expected, clamped)
		})
	}
}
