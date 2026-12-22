//go:build integration

package commands_test

import (
	"beanstack/internal/storagemanager/commands"
	"beanstack/internal/storagemanager/models"
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("releasing a volume", func() {
	releaseVolume := func(command commands.ReleaseVolumeCommand) error {
		_, err := commands.NewReleaseVolumeHandler().Handle(context.Background(), command)

		return err
	}

	It("has nothing to do for a local volume", func() {
		Expect(releaseVolume(commands.ReleaseVolumeCommand{Driver: models.VolumeDriverLocal})).To(Succeed())
	})

	It("refuses a driver it does not know", func() {
		Expect(releaseVolume(commands.ReleaseVolumeCommand{Driver: "unknown"})).To(MatchError(ContainSubstring("unknown volume driver")))
	})
})
