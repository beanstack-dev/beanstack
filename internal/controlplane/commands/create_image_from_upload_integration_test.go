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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("creating an image from an upload", func() {
	var (
		env          *integrationtest.Environment
		ctx          context.Context
		imageStorage services.ImageStorage
		storageRoot  string
		tempRoot     string
	)

	BeforeEach(func(specCtx SpecContext) {
		env, ctx = newEnvironment(specCtx)

		storageRoot = filepath.Join(GinkgoT().TempDir(), "images")
		tempRoot = filepath.Join(GinkgoT().TempDir(), "temp")
		imageStorage = services.NewImageStorage(storageRoot, tempRoot)
	})

	sha256Of := func(data []byte) string {
		sum := sha256.Sum256(data)

		return hex.EncodeToString(sum[:])
	}

	metadata := func(name string) commands.ImageMetadata {
		return commands.ImageMetadata{
			Type:     models.ImageTypeVMImage,
			Arch:     "x86_64",
			Name:     pointer.To(name),
			InitMode: models.InitModeImage,
		}
	}

	upload := func(command commands.CreateImageFromUploadCommand) (commands.CreateImageFromUploadResult, error) {
		if command.Progress == nil {
			command.Progress = func(uint64, *uint64) error { return nil }
		}

		return commands.NewCreateImageFromUploadHandler(env.DBFactory, imageStorage).Handle(ctx, command)
	}

	listed := func() []*models.Image {
		result, err := queries.NewListImagesHandler(env.DBFactory).Handle(ctx, queries.ListImagesQuery{})
		Expect(err).NotTo(HaveOccurred())

		return result.Images
	}

	filesIn := func(directory string) []string {
		var files []string

		err := filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if !entry.IsDir() {
				files = append(files, path)
			}

			return nil
		})
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}

		Expect(err).NotTo(HaveOccurred())

		return files
	}

	It("stores the data under its checksum and records the image", func() {
		data := []byte("the disk of a virtual machine")
		command := commands.CreateImageFromUploadCommand{Metadata: metadata("debian"), Data: bytes.NewReader(data)}

		result, err := upload(command)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Sha256).To(Equal(sha256Of(data)))
		Expect(result.Size).To(Equal(uint64(len(data))))

		stored, err := os.ReadFile(imageStorage.Path(result.Sha256, models.ImageTypeVMImage))
		Expect(err).NotTo(HaveOccurred())
		Expect(stored).To(Equal(data))

		images := listed()
		Expect(images).To(HaveLen(1))
		Expect(images[0].GetSha256()).To(Equal(result.Sha256))
		Expect(*images[0].GetName()).To(Equal("debian"))
		Expect(images[0].GetArch()).To(Equal("x86_64"))
		Expect(images[0].GetType()).To(Equal(models.ImageTypeVMImage))
		Expect(images[0].GetSize()).To(Equal(uint64(len(data))))
	})

	It("leaves nothing in the temporary directory", func() {
		_, err := upload(commands.CreateImageFromUploadCommand{Metadata: metadata("debian"), Data: bytes.NewReader([]byte("data"))})
		Expect(err).NotTo(HaveOccurred())

		Expect(filesIn(tempRoot)).To(BeEmpty())
	})

	It("reports the progress up to the full size", func() {
		data := bytes.Repeat([]byte("x"), 100_000)

		var (
			lastDone  uint64
			lastTotal *uint64
		)

		_, err := upload(commands.CreateImageFromUploadCommand{
			Metadata: metadata("debian"),
			Data:     bytes.NewReader(data),
			Progress: func(done uint64, total *uint64) error {
				lastDone = done
				lastTotal = total

				return nil
			},
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(lastDone).To(Equal(uint64(len(data))))
		Expect(lastTotal).To(BeNil())
	})

	It("accepts the size and the checksum it was told to expect", func() {
		data := []byte("the disk of a virtual machine")
		imageMetadata := metadata("debian")
		imageMetadata.Size = pointer.To(uint64(len(data)))
		imageMetadata.Sha256 = pointer.To(sha256Of(data))

		_, err := upload(commands.CreateImageFromUploadCommand{Metadata: imageMetadata, Data: bytes.NewReader(data)})

		Expect(err).NotTo(HaveOccurred())
	})

	It("refuses data that is not the size it was told to expect, and keeps nothing", func() {
		imageMetadata := metadata("debian")
		imageMetadata.Size = pointer.To(uint64(10))

		_, err := upload(commands.CreateImageFromUploadCommand{Metadata: imageMetadata, Data: bytes.NewReader([]byte("more than ten bytes"))})

		Expect(err).To(MatchError(models.ErrImageSizeMismatch))
		Expect(listed()).To(BeEmpty())
		Expect(filesIn(storageRoot)).To(BeEmpty())
		Expect(filesIn(tempRoot)).To(BeEmpty())
	})

	It("refuses data that does not have the checksum it was told to expect, and keeps nothing", func() {
		imageMetadata := metadata("debian")
		imageMetadata.Sha256 = pointer.To(sha256Of([]byte("something else")))

		_, err := upload(commands.CreateImageFromUploadCommand{Metadata: imageMetadata, Data: bytes.NewReader([]byte("the disk"))})

		Expect(err).To(MatchError(models.ErrImageHashMismatch))
		Expect(listed()).To(BeEmpty())
		Expect(filesIn(storageRoot)).To(BeEmpty())
		Expect(filesIn(tempRoot)).To(BeEmpty())
	})

	It("stops when the progress callback fails, and keeps nothing", func() {
		stop := errors.New("client went away")

		_, err := upload(commands.CreateImageFromUploadCommand{
			Metadata: metadata("debian"),
			Data:     bytes.NewReader([]byte("the disk")),
			Progress: func(uint64, *uint64) error { return stop },
		})

		Expect(err).To(MatchError(stop))
		Expect(listed()).To(BeEmpty())
		Expect(filesIn(storageRoot)).To(BeEmpty())
		Expect(filesIn(tempRoot)).To(BeEmpty())
	})

	It("refuses a name that another image of the same type has", func() {
		_, err := upload(commands.CreateImageFromUploadCommand{Metadata: metadata("debian"), Data: bytes.NewReader([]byte("first"))})
		Expect(err).NotTo(HaveOccurred())

		_, err = upload(commands.CreateImageFromUploadCommand{Metadata: metadata("debian"), Data: bytes.NewReader([]byte("second"))})

		Expect(err).To(MatchError(models.ErrImageNameTaken))
		Expect(listed()).To(HaveLen(1))
	})

	It("keeps one file for two images with the same data", func() {
		data := []byte("the same disk")

		_, err := upload(commands.CreateImageFromUploadCommand{Metadata: metadata("debian"), Data: bytes.NewReader(data)})
		Expect(err).NotTo(HaveOccurred())

		_, err = upload(commands.CreateImageFromUploadCommand{Metadata: metadata("ubuntu"), Data: bytes.NewReader(data)})
		Expect(err).NotTo(HaveOccurred())

		Expect(listed()).To(HaveLen(2))
		Expect(filesIn(storageRoot)).To(HaveLen(1))
	})
})
