package image

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/utils/cliError"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/schollz/progressbar/v3"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var ImportCommandOptions struct {
	Source      string
	Sha256      string
	Name        string
	Description string
}

func ImportCommand() *cli.Command {
	return &cli.Command{
		Name:    "import",
		Usage:   "import an image from a file or url",
		Action:  importCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "source",
				Destination: &ImportCommandOptions.Source,
				UsageText:   "file path or url to the image",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<source>",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "sha256",
				Destination: &ImportCommandOptions.Sha256,
				Usage:       "Specify the hash of the source file, the import fails if the hash differs",
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "name",
				Destination: &ImportCommandOptions.Name,
				Usage:       "Optional name for the image",
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "description",
				Destination: &ImportCommandOptions.Description,
				Usage:       "Optional description for the image",
				OnlyOnce:    true,
			},
		},
	}
}

func importCmd(ctx context.Context, cmd *cli.Command) error {
	if ImportCommandOptions.Source == "" {
		return cliError.NewUsageError(cmd, "source is required")
	}

	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewImagesServiceClient(conn)

	if strings.HasPrefix(ImportCommandOptions.Source, "http://") || strings.HasPrefix(ImportCommandOptions.Source, "https://") {
		return importFromUrl(ctx, client)
	} else {
		return importFromPath(ctx, client)
	}

}

func importFromUrl(ctx context.Context, client northbound.ImagesServiceClient) error {
	metadata := &northbound.ImageMetadata{
		Type: northbound.ImageType_VmImage,
	}

	if ImportCommandOptions.Name != "" {
		metadata.Name = &ImportCommandOptions.Name
	}

	if ImportCommandOptions.Description != "" {
		metadata.Description = &ImportCommandOptions.Description
	}

	if ImportCommandOptions.Sha256 != "" {
		metadata.Sha256 = &ImportCommandOptions.Sha256
	}

	stream, err := client.CreateImageFromUrl(ctx, &northbound.CreateImageFromUrlRequest{
		Metadata: metadata,
		Source:   ImportCommandOptions.Source,
	})
	if err != nil {
		return fmt.Errorf("calling northbound import image endpoint: %w", err)
	}

	fmt.Printf("importing from %s\n", ImportCommandOptions.Source)

	bar := progressbar.New64(-1)

	var sha256 string

	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}

		if resp.TotalBytes != nil {
			bar.ChangeMax64(int64(*resp.TotalBytes))
		}

		_ = bar.Set64(int64(resp.ProgressBytes))

		if resp.Sha256 != nil {
			sha256 = *resp.Sha256
		}
	}

	_ = bar.Finish()

	fmt.Printf("completed import with hash %q\n", sha256)

	return nil
}

func importFromPath(ctx context.Context, client northbound.ImagesServiceClient) error {
	f, err := os.Open(ImportCommandOptions.Source)
	if err != nil {
		return fmt.Errorf("failed to open %q: %w", ImportCommandOptions.Source, err)
	}

	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat %q: %w", ImportCommandOptions.Source, err)
	}

	metadata := &northbound.ImageMetadata{
		Type: northbound.ImageType_VmImage,
		Size: pointer.To(uint64(stat.Size())),
	}

	if ImportCommandOptions.Name != "" {
		metadata.Name = &ImportCommandOptions.Name
	}

	if ImportCommandOptions.Description != "" {
		metadata.Description = &ImportCommandOptions.Description
	}

	if ImportCommandOptions.Sha256 != "" {
		metadata.Sha256 = &ImportCommandOptions.Sha256
	}

	bidi, err := client.CreateImageFromUpload(ctx)
	if err != nil {
		return err
	}

	defer bidi.CloseSend()

	err = bidi.Send(&northbound.CreateImageFromUploadRequest{
		Metadata: metadata,
	})
	if err != nil {
		return err
	}

	errCh := make(chan error)
	responseCh := make(chan *northbound.CreateImageFromUploadResponse)

	go func() {
		errCh <- func() error {
			buf := make([]byte, 4096)
			for {
				n, err := f.Read(buf)
				if err == io.EOF {
					break
				}
				if err != nil {
					return err
				}

				err = bidi.Send(&northbound.CreateImageFromUploadRequest{
					Data: buf[:n],
				})
				if err != nil {
					return err
				}
			}

			_ = bidi.CloseSend()

			return nil
		}()
	}()

	go func() {
		errCh <- func() error {

			for {
				res, err := bidi.Recv()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					return err
				}

				responseCh <- res
			}

			return nil
		}()
	}()

	var errs []error
	var sha256 string

	bar := progressbar.DefaultBytes(int64(*metadata.Size), "uploading image")

loop:
	for {
		select {
		case resp := <-responseCh:
			if resp.Sha256 != nil {
				sha256 = *resp.Sha256
			}

			if resp.TotalBytes != nil {
				bar.ChangeMax64(int64(*resp.TotalBytes))
			}

			_ = bar.Set64(int64(resp.ProgressBytes))

		case err := <-errCh:
			errs = append(errs, err)
			if len(errs) == 2 {
				break loop
			}
		}
	}

	err = errors.Join(errs...)
	if err != nil {
		return err
	}

	_ = bar.Finish()

	fmt.Printf("completed import with hash %q\n", sha256)

	return nil
}
