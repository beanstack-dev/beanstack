package main

import (
	"archive/tar"
	"beanstack/internal/utils/files"
	"beanstack/internal/utils/pointer"
	"beanstack/oci/download"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/firecracker-microvm/firecracker-go-sdk/client/models"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"golang.org/x/sys/unix"

	firecracker "github.com/firecracker-microvm/firecracker-go-sdk"
)

func main() {
	redownload := true
	ociStorageDirectory := "storage"
	url := "alpine"

	imageRef, err := download.ParseImageRef(url)
	if err != nil {
		panic(fmt.Errorf("parsing oci image ref: %w", err))
	}

	fmt.Printf("Downloading image %q\n", imageRef.String())

	hash := imageRef.Hash()

	if redownload {
		_ = os.RemoveAll(path.Join(ociStorageDirectory, hash))
	}

	completedMarkerPath := path.Join(ociStorageDirectory, hash, "completed")
	exists, err := files.Exists(completedMarkerPath)
	if err != nil {
		panic(fmt.Errorf("checking if image directory exists: %w", err))
	}

	if exists {
		fmt.Println("Image already downloaded")
		return
	}

	err = os.RemoveAll(path.Join(ociStorageDirectory, hash))
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		panic(fmt.Errorf("removing existing image directory: %w", err))
	}

	err = os.MkdirAll(path.Join(ociStorageDirectory, hash), 0755)
	if err != nil {
		panic(fmt.Errorf("creating image directory: %w", err))
	}

	downloadSession, err := download.NewSession(imageRef)
	if err != nil {
		panic(fmt.Errorf("creating download session: %w", err))
	}

	manifest, err := downloadSession.FetchManifest()
	if err != nil {
		panic(fmt.Errorf("fetching manifest: %w", err))
	}

	manifestFile, err := os.Create(path.Join(ociStorageDirectory, hash, "manifest.json"))
	if err != nil {
		panic(fmt.Errorf("creating manifest file: %w", err))
	}
	defer manifestFile.Close()

	err = json.NewEncoder(manifestFile).Encode(manifest)
	if err != nil {
		panic(fmt.Errorf("encoding manifest: %w", err))
	}

	config, err := downloadSession.FetchConfig(manifest.Config.Digest)
	if err != nil {
		panic(fmt.Errorf("fetching config: %w", err))
	}

	configFile, err := os.Create(path.Join(ociStorageDirectory, hash, "config.json"))
	if err != nil {
		panic(fmt.Errorf("creating config file: %w", err))
	}
	defer configFile.Close()

	err = json.NewEncoder(configFile).Encode(config)
	if err != nil {
		panic(fmt.Errorf("encoding config: %w", err))
	}

	for _, layer := range manifest.Layers {
		layerReadCloser, err := downloadSession.FetchLayer(layer.Digest, layer.MediaType)
		if err != nil {
			panic(fmt.Errorf("fetching layer %q: %w", layer.Digest.Hex(), err))
		}
		defer layerReadCloser.Close()

		layerPath := path.Join(ociStorageDirectory, hash, layer.Digest.Hex())
		err = os.MkdirAll(path.Dir(layerPath), 0755)
		if err != nil {
			panic(fmt.Errorf("creating layer directory: %w", err))
		}

		layerFile, err := os.Create(layerPath)
		if err != nil {
			panic(fmt.Errorf("creating layer file: %w", err))
		}
		defer layerFile.Close()

		_, err = io.Copy(layerFile, layerReadCloser)
		if err != nil {
			panic(fmt.Errorf("copying layer data: %w", err))
		}
	}

	err = os.WriteFile(completedMarkerPath, []byte{}, 0644)
	if err != nil {
		panic(fmt.Errorf("writing completed marker: %w", err))
	}

	fmt.Println("Image downloaded successfully")

	// #######################################################

	prepareMicroVmDirectory(url, "test")
	startMicroVm("test")

	return
}

func startMicroVm(name string) {
	fmt.Printf("Starting microvm %q\n", name)

	microVmDirectory := "microVms"

	microVmDir := path.Join(microVmDirectory, name)

	vcpu := int64(2)
	mem := int64(2048)

	jailerBaseDir := "jailer"

	err := os.RemoveAll(jailerBaseDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		panic(fmt.Errorf("removing existing jailer directory: %w", err))
	}

	err = os.MkdirAll(jailerBaseDir, 0755)
	if err != nil {
		fmt.Printf("Failed to create jailer directory: %v\n", err)
		return
	}

	cfg := firecracker.Config{
		SocketPath:      "firecracker.sock",
		KernelImagePath: filepath.Join(microVmDir, "kernel"),
		KernelArgs:      "console=ttyS0 reboot=k panic=1 pci=off root=/dev/vda ro init=/bin/sh",
		Drives: []models.Drive{
			{
				DriveID:      pointer.To("rootfs"),
				PathOnHost:   pointer.To(filepath.Join(microVmDir, "ext4.img")),
				IsRootDevice: pointer.To(true), IsReadOnly: pointer.To(true),
			},
		},
		MachineCfg: models.MachineConfiguration{
			VcpuCount:       &vcpu,
			MemSizeMib:      &mem,
			Smt:             pointer.To(false),
			TrackDirtyPages: false},
		JailerCfg: &firecracker.JailerConfig{ID: name, JailerBinary: "/usr/local/bin/jailer", ChrootBaseDir: jailerBaseDir, GID: pointer.To(1000), UID: pointer.To(1000),
			NumaNode:       pointer.To(0), // must be set or it results in a nil pointer
			ChrootStrategy: firecracker.NewNaiveChrootStrategy(filepath.Join(microVmDir, "kernel")),
			Daemonize:      true, // <== works without this
			ExecFile:       "/usr/local/bin/firecracker",
			CgroupVersion:  "2",
		},
	}

	cfg := firecracker.Config{
		SocketPath:      "firecracker.sock",
		KernelImagePath: filepath.Join(microVmDir, "kernel"),
		KernelArgs:      "console=ttyS0 reboot=k panic=1 pci=off root=/dev/vda ro init=/bin/sh",
		Drives: []models.Drive{
			{
				DriveID:      pointer.To("rootfs"),
				PathOnHost:   pointer.To(filepath.Join(microVmDir, "ext4.img")),
				IsRootDevice: pointer.To(true),
				IsReadOnly:   pointer.To(true),
			},
		},
		MachineCfg: models.MachineConfiguration{
			VcpuCount:       &vcpu,
			MemSizeMib:      &mem,
			Smt:             pointer.To(false),
			TrackDirtyPages: false,
		},
		JailerCfg: &firecracker.JailerConfig{
			ID:             name,
			JailerBinary:   "/usr/local/bin/jailer",
			ChrootBaseDir:  jailerBaseDir,
			GID:            pointer.To(1000),
			UID:            pointer.To(1000),
			NumaNode:       pointer.To(0),
			ChrootStrategy: firecracker.NewNaiveChrootStrategy(filepath.Join(microVmDir, "kernel")),
			Daemonize:      true,
			Stdout:         os.Stdout,
			Stderr:         os.Stderr,
			Stdin:          os.Stdin,
			ExecFile:       "/usr/local/bin/firecracker",
			CgroupVersion:  "2",
		},
	}

	fmt.Printf("Starting microvm with config %+v\n", cfg)
	m, err := firecracker.NewMachine(context.Background(), cfg)
	if err != nil {
		panic(fmt.Errorf("creating microvm machine: %w", err))
	}

	m.Handlers.FcInit = m.Handlers.FcInit.AppendAfter("fcinit.BootstrapLogging", firecracker.Handler{
		Name: "beanstack.WaitForSocket",
		Fn: func(ctx context.Context, machine *firecracker.Machine) error {
			deadline := time.Now().Add(time.Second * 5)
			for time.Now().Before(deadline) {
				_, err := os.Stat(path.Join(jailerBaseDir, "firecracker", name, "root", "firecracker.sock"))
				if err == nil {
					return nil
				}
				time.Sleep(time.Millisecond * 100)
			}
			return fmt.Errorf("timed out waiting for socket")
		},
	})

	fmt.Printf("Copying firecracker binary to jailer directory\n")
	m, err := firecracker.NewMachine(context.Background(), cfg)
	err = m.Start(context.Background())
	if err != nil {
		panic(fmt.Errorf("starting microvm: %w", err))
	}

	fmt.Println("Microvm started successfully")
}

func prepareMicroVmDirectory(url string, name string) {
	fmt.Printf("Preparing microvm directory for %q\n", url)
	imageRef, err := download.ParseImageRef(url)
	if err != nil {
		panic(fmt.Errorf("parsing oci image ref: %w", err))
	}

	hash := imageRef.Hash()

	ociStorageDirectory := "storage"
	microVmDirectory := "microVms"

	storagePath := path.Join(ociStorageDirectory, hash)
	microVmPath := path.Join(microVmDirectory, name)

	err = os.RemoveAll(microVmPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		panic(fmt.Errorf("removing existing microvm directory: %w", err))
	}
	err = os.MkdirAll(microVmPath, 0755)
	if err != nil {
		panic(fmt.Errorf("creating microvm directory: %w", err))
	}

	err = os.CopyFS(microVmPath, os.DirFS(storagePath))
	if err != nil {
		panic(fmt.Errorf("copying image to microvm directory: %w", err))
	}

	kernel := "https://s3.amazonaws.com/spec.ccfc.min/firecracker-ci/v1.14/x86_64/vmlinux-6.1.155"
	resp, err := http.Get(kernel)
	if err != nil {
		panic(fmt.Errorf("downloading kernel: %w", err))
	}
	defer resp.Body.Close()

	kernelFilePath := path.Join(microVmPath, "kernel")
	kernelFile, err := os.Create(kernelFilePath)
	if err != nil {
		panic(fmt.Errorf("creating kernel file: %w", err))
	}
	defer kernelFile.Close()

	_, err = io.Copy(kernelFile, resp.Body)

	manifestFile, err := os.Open(path.Join(storagePath, "manifest.json"))
	if err != nil {
		panic(fmt.Errorf("opening manifest file: %w", err))
	}
	defer manifestFile.Close()

	var manifest v1.Manifest
	err = json.NewDecoder(manifestFile).Decode(&manifest)
	if err != nil {
		panic(fmt.Errorf("decoding manifest: %w", err))
	}

	mntPath := path.Join(microVmPath, "rootfs")
	err = createAndMountExt4(microVmPath, mntPath)
	if err != nil {
		panic(fmt.Errorf("creating and mounting ext4 filesystem: %w", err))
	}

	for _, layer := range manifest.Layers {
		tarFile, err := os.Open(path.Join(microVmPath, layer.Digest.Hex()))
		if err != nil {
			panic(fmt.Errorf("opening layer tar file: %w", err))
		}
		defer tarFile.Close()

		err = Untar(mntPath, tarFile)
		if err != nil {
			panic(fmt.Errorf("untarring layer tar file: %w", err))
		}

		err = os.Remove(path.Join(microVmPath, layer.Digest.Hex()))
		if err != nil {
			panic(fmt.Errorf("removing layer tar file: %w", err))
		}
	}

	err = unix.Unmount(mntPath, 0)
	if err != nil {
		panic(fmt.Errorf("unmounting ext4 filesystem: %w", err))
	}
}

func createAndMountExt4(storagePath string, mntPath string) error {
	err := os.MkdirAll(storagePath, 0755)
	if err != nil {
		return fmt.Errorf("creating rootfs directory: %w", err)
	}

	err = os.MkdirAll(mntPath, 0755)
	if err != nil {
		return fmt.Errorf("creating mount directory: %w", err)
	}

	f, err := os.OpenFile(path.Join(storagePath, "ext4.img"), os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("opening ext4 image file: %w", err)
	}
	bytes, _ := humanize.ParseBytes("1GiB")
	err = f.Truncate(int64(bytes))
	if err != nil {
		return fmt.Errorf("truncating ext4 image file: %w", err)
	}
	err = f.Close()
	if err != nil {
		return fmt.Errorf("closing ext4 image file: %w", err)
	}

	err = run("mkfs.ext4", "-F", "-m", "0", path.Join(storagePath, "ext4.img"))
	if err != nil {
		return fmt.Errorf("creating ext4 filesystem: %w", err)
	}

	err = run("mount", "-o", "loop", path.Join(storagePath, "ext4.img"), mntPath)
	if err != nil {
		return fmt.Errorf("mounting ext4 filesystem: %w", err)
	}

	return nil
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("running %s: %w", name, err)
	}

	return nil
}

func Untar(dst string, r io.Reader) error {
	tr := tar.NewReader(r)

	for {
		header, err := tr.Next()

		switch {

		// if no more files are found return
		case err == io.EOF:
			return nil

		// return any other error
		case err != nil:
			return err

		// if the header is nil, just skip it (not sure how this happens)
		case header == nil:
			continue
		}

		// the target location where the dir/file should be created
		target := filepath.Join(dst, header.Name)

		// the following switch could also be done using fi.Mode(), not sure if there
		// a benefit of using one vs. the other.
		// fi := header.FileInfo()

		// check the file type
		switch header.Typeflag {

		// if its a dir and it doesn't exist create it
		case tar.TypeDir:
			if _, err := os.Stat(target); err != nil {
				if err := os.MkdirAll(target, 0755); err != nil {
					return err
				}
			}

		case tar.TypeSymlink:
			err := os.Symlink(header.Linkname, target)
			if err != nil {
				return err
			}

		// if it's a file create it
		case tar.TypeReg:
			f, err := os.OpenFile(target, os.O_CREATE|os.O_RDWR, os.FileMode(header.Mode))
			if err != nil {
				return err
			}

			// copy over contents
			if _, err := io.Copy(f, tr); err != nil {
				return err
			}

			// manually close here after each file operation; defering would cause each file close
			// to wait until all operations have completed.
			_ = f.Close()

		case tar.TypeLink:
			err := os.Link(filepath.Join(dst, header.Linkname), target)
			if err != nil {
				return err
			}

		default:
			fmt.Printf("unknown file type %v in tar header\n", header.Typeflag)
		}
	}
}
