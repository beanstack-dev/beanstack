//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/utils/pointer"
	"bytes"
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("deleting an image", func() {
	var (
		env          *integrationtest.Environment
		ctx          context.Context
		imageStorage services.ImageStorage
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		imageStorage = services.NewImageStorage(filepath.Join(GinkgoT().TempDir(), "images"), filepath.Join(GinkgoT().TempDir(), "temp"))
	})

	upload := func(name string, data string) string {
		result, err := commands.NewCreateImageFromUploadHandler(env.DBFactory, imageStorage).Handle(ctx, commands.CreateImageFromUploadCommand{
			Metadata: commands.ImageMetadata{Type: models.ImageTypeVMImage, Arch: "x86_64", Name: pointer.To(name), InitMode: models.InitModeImage},
			Data:     bytes.NewReader([]byte(data)),
			Progress: func(uint64, *uint64) error { return nil },
		})
		Expect(err).NotTo(HaveOccurred())

		return result.Sha256
	}

	deleteImage := func(identifier string) error {
		_, err := commands.NewDeleteImageHandler(env.DBFactory, imageStorage).Handle(ctx, commands.DeleteImageCommand{Identifier: identifier})

		return err
	}

	listed := func() []string {
		result, err := queries.NewListImagesHandler(env.DBFactory).Handle(ctx, queries.ListImagesQuery{})
		Expect(err).NotTo(HaveOccurred())

		names := make([]string, 0, len(result.Images))
		for _, image := range result.Images {
			names = append(names, *image.GetName())
		}

		return names
	}

	fileExists := func(sha256 string) bool {
		_, err := os.Stat(imageStorage.Path(sha256, models.ImageTypeVMImage))

		return err == nil
	}

	It("removes the image and its file", func() {
		sha256 := upload("debian", "the disk")

		Expect(deleteImage("debian")).To(Succeed())

		Expect(listed()).To(BeEmpty())
		Expect(fileExists(sha256)).To(BeFalse())
	})

	It("finds the image by its checksum as well as by its name", func() {
		sha256 := upload("debian", "the disk")

		Expect(deleteImage(sha256)).To(Succeed())

		Expect(listed()).To(BeEmpty())
	})

	It("leaves the other images and their files alone", func() {
		upload("debian", "the disk")
		other := upload("ubuntu", "another disk")

		Expect(deleteImage("debian")).To(Succeed())

		Expect(listed()).To(ConsistOf("ubuntu"))
		Expect(fileExists(other)).To(BeTrue())
	})

	It("keeps the file while another image still uses it", func() {
		sha256 := upload("debian", "the disk")
		upload("ubuntu", "the disk")

		Expect(deleteImage("debian")).To(Succeed())

		Expect(listed()).To(ConsistOf("ubuntu"))
		Expect(fileExists(sha256)).To(BeTrue())

		Expect(deleteImage("ubuntu")).To(Succeed())

		Expect(fileExists(sha256)).To(BeFalse())
	})

	It("removes the image whose file is already gone", func() {
		sha256 := upload("debian", "the disk")
		Expect(os.Remove(imageStorage.Path(sha256, models.ImageTypeVMImage))).To(Succeed())

		Expect(deleteImage("debian")).To(Succeed())

		Expect(listed()).To(BeEmpty())
	})

	It("refuses an image that does not exist", func() {
		upload("debian", "the disk")

		Expect(deleteImage("missing")).To(MatchError(models.ErrImageNotFound))

		Expect(listed()).To(ConsistOf("debian"))
	})

	It("keeps an image that an instance uses", func() {
		upload("debian", "the disk")

		imageID, err := env.IdentifierLookup.ImageID(ctx, "debian")
		Expect(err).NotTo(HaveOccurred())
		saveInstance(ctx, env, "web", saveNode(ctx, env, "10.255.0.1").GetID(), imageID, models.InstanceStateRunning, models.NewVMDetails("", "", "", ""))

		err = deleteImage("debian")

		Expect(err).To(HaveOccurred())
		Expect(listed()).To(ConsistOf("debian"))
	})
})
