//go:build integration

package commands_test

import (
	"beanstack/api/types"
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

var _ = Describe("creating a volume", func() {
	var (
		env *integrationtest.Environment
		ctx context.Context
	)

	BeforeEach(func() {
		env = newEnvironment()
		ctx = context.Background()
	})

	create := func(command commands.CreateVolumeCommand) error {
		_, err := commands.NewCreateVolumeHandler(env.Endpoints()).Handle(ctx, command)

		return err
	}

	It("asks the volume service for a volume of the pool, size and content", func() {
		id := uuid.New()
		poolID := uuid.NewString()

		Expect(create(commands.CreateVolumeCommand{ID: id, PoolID: poolID, SizeBytes: 10 << 30, Content: types.VolumeContent_VOLUME_CONTENT_BLOCK})).To(Succeed())

		requests := env.Managers.CreatedVolumes()
		Expect(requests).To(HaveLen(1))
		Expect(requests[0].GetId()).To(Equal(id.String()))
		Expect(requests[0].GetPoolId()).To(Equal(poolID))
		Expect(requests[0].GetSizeBytes()).To(Equal(uint64(10 << 30)))
		Expect(requests[0].GetContent()).To(Equal(types.VolumeContent_VOLUME_CONTENT_BLOCK))
	})

	It("passes on the refusal of the volume service", func() {
		env.Managers.Refuse(integrationtest.VolumeService, connect.NewError(connect.CodeInternal, errors.New("no")))

		err := create(commands.CreateVolumeCommand{ID: uuid.New()})

		Expect(err).To(HaveOccurred())
		Expect(err).NotTo(MatchError(models.ErrManagerUnavailable))
	})

	It("answers that the manager is unavailable when it is not running", func() {
		env.Managers.Stop()

		err := create(commands.CreateVolumeCommand{ID: uuid.New()})

		Expect(err).To(MatchError(models.ErrManagerUnavailable))
	})
})
