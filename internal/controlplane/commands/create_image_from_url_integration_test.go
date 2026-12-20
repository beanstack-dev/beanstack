//go:build integration

package commands_test

import (
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/integrationtest"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/utils/pointer"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("creating an image from a url", func() {
	var (
		env          *integrationtest.Environment
		ctx          context.Context
		imageStorage services.ImageStorage
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		imageStorage = services.NewImageStorage(filepath.Join(GinkgoT().TempDir(), "images"), filepath.Join(GinkgoT().TempDir(), "temp"))
	})

	serve := func(data []byte) string {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.URL.Path != "/disk.qcow2" {
				writer.WriteHeader(http.StatusNotFound)

				return
			}

			_, err := writer.Write(data)
			Expect(err).NotTo(HaveOccurred())
		}))

		DeferCleanup(server.Close)

		return server.URL
	}

	metadata := func(name string) commands.ImageMetadata {
		return commands.ImageMetadata{
			Type:     models.ImageTypeVMImage,
			Arch:     "x86_64",
			Name:     pointer.To(name),
			InitMode: models.InitModeImage,
		}
	}

	createFrom := func(source string, imageMetadata commands.ImageMetadata) (commands.CreateImageFromURLResult, error) {
		return commands.NewCreateImageFromURLHandler(env.DBFactory, imageStorage).Handle(ctx, commands.CreateImageFromURLCommand{
			Source:   source,
			Metadata: imageMetadata,
			Progress: func(uint64, *uint64) error { return nil },
		})
	}

	listed := func() []*models.Image {
		result, err := queries.NewListImagesHandler(env.DBFactory).Handle(ctx, queries.ListImagesQuery{})
		Expect(err).NotTo(HaveOccurred())

		return result.Images
	}

	It("downloads the data, stores it under its checksum and records the image", func() {
		data := []byte("the disk of a virtual machine")
		sum := sha256.Sum256(data)

		result, err := createFrom(serve(data)+"/disk.qcow2", metadata("debian"))

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Sha256).To(Equal(hex.EncodeToString(sum[:])))

		stored, err := os.ReadFile(imageStorage.Path(result.Sha256, models.ImageTypeVMImage))
		Expect(err).NotTo(HaveOccurred())
		Expect(stored).To(Equal(data))

		images := listed()
		Expect(images).To(HaveLen(1))
		Expect(*images[0].GetName()).To(Equal("debian"))
		Expect(images[0].GetSize()).To(Equal(uint64(len(data))))
	})

	It("refuses a declared size that is not the size the server announces", func() {
		imageMetadata := metadata("debian")
		imageMetadata.Size = pointer.To(uint64(3))

		_, err := createFrom(serve([]byte("the disk of a virtual machine"))+"/disk.qcow2", imageMetadata)

		Expect(err).To(MatchError(models.ErrImageSizeMismatch))
		Expect(listed()).To(BeEmpty())
	})

	It("refuses data that does not have the checksum it was told to expect", func() {
		imageMetadata := metadata("debian")
		other := sha256.Sum256([]byte("something else"))
		imageMetadata.Sha256 = pointer.To(hex.EncodeToString(other[:]))

		_, err := createFrom(serve([]byte("the disk"))+"/disk.qcow2", imageMetadata)

		Expect(err).To(MatchError(models.ErrImageHashMismatch))
		Expect(listed()).To(BeEmpty())
	})

	It("refuses a source the server does not have", func() {
		_, err := createFrom(serve([]byte("the disk"))+"/missing.qcow2", metadata("debian"))

		Expect(err).To(MatchError(models.ErrImageSourceUnavailable))
		Expect(listed()).To(BeEmpty())
	})

	It("refuses a source that does not answer", func() {
		server := httptest.NewServer(http.NotFoundHandler())
		address := server.URL
		server.Close()

		_, err := createFrom(address+"/disk.qcow2", metadata("debian"))

		Expect(err).To(MatchError(models.ErrImageSourceUnavailable))
	})

	It("refuses an oci source for an image type that does not come from a registry", func() {
		_, err := createFrom("oci://registry.example.com/debian:latest", metadata("debian"))

		Expect(err).To(MatchError(models.ErrImageTypeNotFromOci))
		Expect(listed()).To(BeEmpty())
	})

	It("refuses a registry that does not answer", func() {
		server := httptest.NewServer(http.NotFoundHandler())
		registry := strings.TrimPrefix(server.URL, "http://")
		server.Close()

		imageMetadata := metadata("debian")
		imageMetadata.Type = models.ImageTypeContainerImage

		_, err := createFrom("http://"+registry+"/library/debian:latest", imageMetadata)

		Expect(err).To(MatchError(models.ErrImageSourceUnavailable))
		Expect(listed()).To(BeEmpty())
	})
})
