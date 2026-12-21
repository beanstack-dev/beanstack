//go:build integration

package commands_test

import (
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/integrationtest"
	"beanstack/internal/agent/models"
	"context"
	"errors"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("deleting a volume", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	deleteVolume := func(command commands.DeleteVolumeCommand) error {
		_, err := commands.NewDeleteVolumeHandler(env.Endpoints()).Handle(ctx, command)

		return err
	}

	It("asks the volume service to delete the volume of the pool", func() {
		id := uuid.New()
		poolID := uuid.NewString()

		Expect(deleteVolume(commands.DeleteVolumeCommand{ID: id, PoolID: poolID})).To(Succeed())

		requests := env.Managers.DeletedVolumes()
		Expect(requests).To(HaveLen(1))
		Expect(requests[0].GetId()).To(Equal(id.String()))
		Expect(requests[0].GetPoolId()).To(Equal(poolID))
	})

	It("passes on the refusal of the volume service", func() {
		env.Managers.Refuse(integrationtest.VolumeService, connect.NewError(connect.CodeInternal, errors.New("no")))

		err := deleteVolume(commands.DeleteVolumeCommand{ID: uuid.New()})

		Expect(err).To(HaveOccurred())
		Expect(err).NotTo(MatchError(models.ErrManagerUnavailable))
	})

	It("answers that the manager is unavailable when it is not running", func() {
		env.Managers.Stop()

		err := deleteVolume(commands.DeleteVolumeCommand{ID: uuid.New()})

		Expect(err).To(MatchError(models.ErrManagerUnavailable))
	})
})
