package image

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"beanstack/internal/utils/output"
	"beanstack/internal/utils/pointer"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"connectrpc.com/connect"
	"github.com/schollz/progressbar/v3"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

var ImportCommandOptions struct {
	Source      string
	Sha256      string
	Name        string
	Description string
	Arch        string
	Type        string
	InitMode    string
	Quiet       bool
}

func ImportCommand() *cli.Command {
	return &cli.Command{
		Name:        "import",
		Usage:       "import an image from a file or url",
		Description: "Specify either a file path to upload or a URL to retrieve the image from. Use the oci:// scheme for OCI (container) registries like docker.io.",
		Action:      importCmd,
		Suggest:     true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "type",
				Destination: &ImportCommandOptions.Type,
				UsageText:   "type of image (vm, rootfs, kernel, oci)",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
			&cli.StringArg{
				Name:        "source",
				Destination: &ImportCommandOptions.Source,
				UsageText:   "file path or url to the image",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<type> <source>",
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
			&cli.StringFlag{
				Name:        "arch",
				Destination: &ImportCommandOptions.Arch,
				Usage:       "Machine architecture of the image",
				DefaultText: "x86_64",
				Value:       "x86_64",
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "init-mode",
				Destination: &ImportCommandOptions.InitMode,
				Usage:       "who provides init in a microvm guest: image (boot the rootfs's own init) or beanstack (beanstack's guest init runs the image entrypoint), rootfs images only",
				DefaultText: "beanstack for oci:// sources, otherwise image",
				OnlyOnce:    true,
			},
			&cli.BoolFlag{
				Name:        "quiet",
				Destination: &ImportCommandOptions.Quiet,
				Usage:       "suppress progress output",
				OnlyOnce:    true,
			},
		},
	}
}

func getImageType(imageType string, cmd *cli.Command) (northbound.ImageType, error) {
	switch imageType {
	case "vm":
		return northbound.ImageType_IMAGE_TYPE_VM, nil
	case "rootfs", "microvm-rootfs":
		return northbound.ImageType_IMAGE_TYPE_MICROVM_ROOTFS, nil
	case "kernel", "microvm-kernel":
		return northbound.ImageType_IMAGE_TYPE_MICROVM_KERNEL, nil
	case "oci":
		return northbound.ImageType_IMAGE_TYPE_CONTAINER, nil
	default:
		return 0, cliError.NewUsageError(cmd, "image type can only be one of: vm, rootfs, kernel, oci")
	}
}

func buildInitMode(imageType northbound.ImageType, source string) (types.InitMode, error) {
	if imageType != northbound.ImageType_IMAGE_TYPE_MICROVM_ROOTFS {
		if ImportCommandOptions.InitMode != "" {
			return 0, fmt.Errorf("--init-mode only applies to rootfs images")
		}

		return types.InitMode_INIT_MODE_IMAGE, nil
	}

	switch ImportCommandOptions.InitMode {
	case "image":
		return types.InitMode_INIT_MODE_IMAGE, nil

	case "beanstack":
		return types.InitMode_INIT_MODE_BEANSTACK, nil

	case "":
		if strings.HasPrefix(source, "oci://") {
			return types.InitMode_INIT_MODE_BEANSTACK, nil
		}

		return types.InitMode_INIT_MODE_IMAGE, nil

	default:
		return 0, fmt.Errorf("unknown --init-mode %q, expected image or beanstack", ImportCommandOptions.InitMode)
	}
}

func importCmd(ctx context.Context, cmd *cli.Command) error {
	imageType, err := getImageType(ImportCommandOptions.Type, cmd)
	if err != nil {
		return err
	}

	if ImportCommandOptions.Source == "" {
		return cliError.NewUsageError(cmd, "source is required")
	}

	initMode, err := buildInitMode(imageType, ImportCommandOptions.Source)
	if err != nil {
		return err
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewImagesServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	if isURL(ImportCommandOptions.Source) {
		return importFromURL(ctx, client, imageType, initMode)
	}

	return importFromPath(ctx, client, imageType, initMode)
}

type progressReporter interface {
	ChangeMax64(newMax int64)
	Set64(num int64) error
	Finish() error
}

type noopProgressReporter struct{}

func (noopProgressReporter) ChangeMax64(int64) {}
func (noopProgressReporter) Set64(int64) error { return nil }
func (noopProgressReporter) Finish() error     { return nil }

func newProgressReporter(label string, total int64) progressReporter {
	if ImportCommandOptions.Quiet || commands.GlobalFlags.OutputFormat != "plain" {
		return noopProgressReporter{}
	}

	if total > 0 {
		return progressbar.DefaultBytes(total, label)
	}

	return progressbar.New64(total)
}

type ImportCommandOutput struct {
	Sha256 string `json:"sha256" yaml:"sha256"`
}

func (i ImportCommandOutput) FormatPlain(writer io.Writer) error {
	_, err := fmt.Fprintf(writer, "completed import with hash %q\n", i.Sha256)
	return err
}

func (i ImportCommandOutput) FormatJSON(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(i)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (i ImportCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(i)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func isURL(source string) bool {
	for _, prefix := range []string{"http://", "https://", "oci://"} {
		if strings.HasPrefix(source, prefix) {
			return true
		}
	}

	return false
}

func importFromURL(ctx context.Context, client northboundconnect.ImagesServiceClient, imageType northbound.ImageType, initMode types.InitMode) error {
	metadata := &northbound.ImageMetadata{
		Type:     imageType,
		InitMode: initMode,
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

	metadata.Arch = ImportCommandOptions.Arch

	stream, err := client.CreateImageFromURL(ctx, connect.NewRequest(&northbound.CreateImageFromURLRequest{
		Metadata: metadata,
		Source:   ImportCommandOptions.Source,
	}))
	if err != nil {
		return fmt.Errorf("calling northbound import image endpoint: %w", err)
	}
	defer logging.CloseAndLog(ctx, stream, "CreateImageFromURL stream")

	if commands.GlobalFlags.OutputFormat == "plain" {
		fmt.Printf("importing from %s\n", ImportCommandOptions.Source)
	}

	bar := newProgressReporter("importing", -1)

	var sha256 string

	for stream.Receive() {
		resp := stream.Msg()

		if resp.Progress != nil {
			if resp.Progress.Total != nil {
				bar.ChangeMax64(int64(*resp.Progress.Total)) //nolint:gosec // Byte counts stay below 2^63.
			}

			_ = bar.Set64(int64(resp.Progress.Current)) //nolint:gosec // Byte counts stay below 2^63.
		}

		if resp.Sha256 != nil {
			sha256 = *resp.Sha256
		}
	}

	err = stream.Err()
	if err != nil {
		return err
	}

	_ = bar.Finish()

	output.WriteOutput(ImportCommandOutput{Sha256: sha256}, commands.GlobalFlags.OutputFormat)

	return nil
}

func importFromPath(ctx context.Context, client northboundconnect.ImagesServiceClient, imageType northbound.ImageType, initMode types.InitMode) error {
	f, err := os.Open(ImportCommandOptions.Source)
	if err != nil {
		return fmt.Errorf("failed to open %q: %w", ImportCommandOptions.Source, err)
	}

	defer logging.CloseAndLog(ctx, f, "image source file")

	stat, err := f.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat %q: %w", ImportCommandOptions.Source, err)
	}

	metadata := &northbound.ImageMetadata{
		Type:     imageType,
		Size:     pointer.To(uint64(stat.Size())), //nolint:gosec // File sizes are never negative.
		Arch:     ImportCommandOptions.Arch,
		InitMode: initMode,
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

	bidi := client.CreateImageFromUpload(ctx)

	defer func() {
		err := bidi.CloseResponse()
		if err != nil {
			logging.FromContext(ctx).Debugf("closing upload response stream: %s", err)
		}
	}()

	defer func() {
		err := bidi.CloseRequest()
		if err != nil {
			logging.FromContext(ctx).Debugf("closing upload stream: %s", err)
		}
	}()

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
			buf := make([]byte, 256*1024)
			for {
				n, err := f.Read(buf)
				if errors.Is(err, io.EOF) {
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

			_ = bidi.CloseRequest()

			return nil
		}()
	}()

	go func() {
		errCh <- func() error {
			for {
				res, err := bidi.Receive()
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

	var (
		errs   []error
		sha256 string
	)

	bar := newProgressReporter("uploading image", int64(*metadata.Size)) //nolint:gosec // Byte counts stay below 2^63.

loop:
	for {
		select {
		case resp := <-responseCh:
			if resp.Sha256 != nil {
				sha256 = *resp.Sha256
			}

			if resp.TotalBytes != nil {
				bar.ChangeMax64(int64(*resp.TotalBytes)) //nolint:gosec // Byte counts stay below 2^63.
			}

			_ = bar.Set64(int64(resp.ProgressBytes)) //nolint:gosec // Byte counts stay below 2^63.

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

	output.WriteOutput(ImportCommandOutput{Sha256: sha256}, commands.GlobalFlags.OutputFormat)

	return nil
}
