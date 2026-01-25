package main

import (
	"beanstack/internal/utils/files"
	"beanstack/oci/download"
	"beanstack/oci/runtime"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/opencontainers/runtime-spec/specs-go"
	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"archive/tar"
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

	prepareContainerDir(url, "test")
	startContainer("test")

	return
}

func startContainer(name string) {
	ociContainerDirectory := "containers"
	ociRuntimeDirectory := "runtime"

	_ = unix.Unmount(path.Join(ociRuntimeDirectory, name, "rootfs", "merged"), 0)

	var manifest v1.Manifest
	manifestFile, err := os.Open(path.Join(ociContainerDirectory, name, "manifest.json"))
	if err != nil {
		panic(fmt.Errorf("opening manifest file: %w", err))
	}
	defer manifestFile.Close()

	err = json.NewDecoder(manifestFile).Decode(&manifest)
	if err != nil {
		panic(fmt.Errorf("decoding manifest file: %w", err))
	}

	var config v1.Image
	configFile, err := os.Open(path.Join(ociContainerDirectory, name, "config.json"))
	if err != nil {
		panic(fmt.Errorf("opening config file: %w", err))
	}
	defer configFile.Close()

	err = json.NewDecoder(configFile).Decode(&config)
	if err != nil {
		panic(fmt.Errorf("decoding config file: %w", err))
	}

	err = os.RemoveAll(path.Join(ociRuntimeDirectory, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		panic(fmt.Errorf("removing existing container runtime directory: %w", err))
	}
	err = os.MkdirAll(path.Join(ociRuntimeDirectory, name), 0755)
	if err != nil {
		panic(fmt.Errorf("creating container runtime directory: %w", err))
	}

	err = os.MkdirAll(path.Join(ociRuntimeDirectory, name, "rootfs"), 0755)
	if err != nil {
		panic(fmt.Errorf("creating container rootfs directory: %w", err))
	}
	err = os.MkdirAll(path.Join(ociRuntimeDirectory, name, "rootfs", "work"), 0755)
	if err != nil {
		panic(fmt.Errorf("creating container work directory: %w", err))
	}
	err = os.MkdirAll(path.Join(ociRuntimeDirectory, name, "rootfs", "upper"), 0755)
	if err != nil {
		panic(fmt.Errorf("creating container upper directory: %w", err))
	}
	err = os.MkdirAll(path.Join(ociRuntimeDirectory, name, "rootfs", "merged"), 0755)
	if err != nil {
		panic(fmt.Errorf("creating container merged directory: %w", err))
	}

	var lowerDirs []string
	for _, layer := range manifest.Layers {
		lowerDirs = append(lowerDirs, path.Join(ociContainerDirectory, name, "layers", layer.Digest.Hex()))
	}
	slices.Reverse(lowerDirs)

	opts := fmt.Sprintf(
		"lowerdir=%s,upperdir=%s,workdir=%s",
		strings.Join(lowerDirs, ":"),
		path.Join(ociRuntimeDirectory, name, "rootfs", "upper"),
		path.Join(ociRuntimeDirectory, name, "rootfs", "work"),
	)

	err = unix.Mount("overlay", path.Join(ociRuntimeDirectory, name, "rootfs", "merged"), "overlay", 0, opts)
	if err != nil {
		panic(fmt.Errorf("mounting overlay: %w", err))
	}

	err = os.MkdirAll(path.Join(ociRuntimeDirectory, name, "bundle"), 0755)
	if err != nil {
		panic(fmt.Errorf("creating container bundle directory: %w", err))
	}

	err = unix.Symlink(path.Join("/var/home/karo/repos/beanstack", ociRuntimeDirectory, name, "rootfs", "merged"), path.Join(ociRuntimeDirectory, name, "bundle", "rootfs"))
	if err != nil {
		panic(fmt.Errorf("creating container rootfs symlink: %w", err))
	}

	var args []string

	for _, entrypoint := range config.Config.Entrypoint {
		args = append(args, entrypoint)
	}

	for _, cmd := range config.Config.Cmd {
		args = append(args, cmd)
	}

	if len(args) == 0 {
		panic(fmt.Errorf("no entrypoint or cmd specified in container config"))
	}

	cwd := config.Config.WorkingDir
	if cwd == "" {
		cwd = "/"
	}

	args = []string{"/bin/sh", "-i"}

	spec := &specs.Spec{
		Version: specs.Version,

		Root: &specs.Root{
			Path:     path.Join("/var/home/karo/repos/beanstack", ociRuntimeDirectory, name, "rootfs", "merged"),
			Readonly: false,
		},

		Process: &specs.Process{
			Terminal: true,
			Args:     args,
			Cwd:      cwd,
			Env:      config.Config.Env,
			Capabilities: &specs.LinuxCapabilities{
				Bounding:  []string{"CAP_CHOWN", "CAP_DAC_OVERRIDE", "CAP_FOWNER", "CAP_FSETID", "CAP_KILL", "CAP_NET_BIND_SERVICE", "CAP_SETFCAP", "CAP_SETGID", "CAP_SETPCAP", "CAP_SETUID", "CAP_SYS_CHROOT"},
				Effective: []string{"CAP_CHOWN", "CAP_DAC_OVERRIDE", "CAP_FOWNER", "CAP_FSETID", "CAP_KILL", "CAP_NET_BIND_SERVICE", "CAP_SETFCAP", "CAP_SETGID", "CAP_SETPCAP", "CAP_SETUID", "CAP_SYS_CHROOT"},
				Permitted: []string{"CAP_CHOWN", "CAP_DAC_OVERRIDE", "CAP_FOWNER", "CAP_FSETID", "CAP_KILL", "CAP_NET_BIND_SERVICE", "CAP_SETFCAP", "CAP_SETGID", "CAP_SETPCAP", "CAP_SETUID", "CAP_SYS_CHROOT"},
			},
		},

		Linux: &specs.Linux{
			Namespaces: []specs.LinuxNamespace{
				{Type: specs.PIDNamespace},
				{Type: specs.MountNamespace},
				{Type: specs.NetworkNamespace},
				{Type: specs.UTSNamespace},
				{Type: specs.IPCNamespace},
				{Type: specs.TimeNamespace},
			},

			UIDMappings: []specs.LinuxIDMapping{
				{ContainerID: 0, HostID: 100000, Size: 65536},
			},
			GIDMappings: []specs.LinuxIDMapping{
				{ContainerID: 0, HostID: 100000, Size: 65536},
			},
		},

		Mounts: []specs.Mount{
			{Destination: "/proc", Type: "proc", Source: "proc"},
			{Destination: "/sys", Type: "sysfs", Source: "sysfs", Options: []string{"ro"}},
			{Destination: "/dev/pts", Type: "devpts", Source: "devpts", Options: []string{"nosuid", "noexec", "newinstance", "ptmxmode=0666", "mode=0620"}},
		},
	}

	bundleFile, err := os.Create(path.Join(ociRuntimeDirectory, name, "bundle", "config.json"))
	if err != nil {
		panic(fmt.Errorf("creating container config file: %w", err))
	}
	defer bundleFile.Close()

	err = json.NewEncoder(bundleFile).Encode(spec)
	if err != nil {
		panic(fmt.Errorf("encoding container spec: %w", err))
	}

	crun := runtime.NewRuncRuntime("crun")
	_ = crun.Kill(name, syscall.SIGTERM)
	_ = crun.Delete(name, false)

	ptyIo, receiver, errCh := runtime.PtyIo()

	fmt.Println("Creating container...")
	err = crun.Create(name, path.Join("/var/home/karo/repos/beanstack", ociRuntimeDirectory, name, "bundle"), &runtime.CreateOpts{
		IoOptions: ptyIo,
	})
	if err != nil {
		panic(fmt.Errorf("creating container with crun: %w", err))
	}

	select {
	case ptmx := <-receiver:
		if ptmx == nil {
			panic(fmt.Errorf("ptmx receiver closed"))
		}

		fmt.Println("ptmx connected")

		oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
		if err != nil {
			panic(err)
		}
		defer term.Restore(int(os.Stdin.Fd()), oldState)

		go func() {
			_, _ = io.Copy(os.Stdout, ptmx) // container → host terminal
		}()
		go func() {
			_, _ = io.Copy(ptmx, os.Stdin) // host terminal → container
		}()

	case err := <-errCh:
		panic(fmt.Errorf("creating container with crun: %w", err))

	case <-time.Tick(time.Second):
		fmt.Printf("Waiting for container creation to complete...\n")
	}

	fmt.Println("Starting container...")
	err = crun.Start(name)
	if err != nil {
		panic(fmt.Errorf("starting container with crun: %w", err))
	}

	fmt.Println("Container started successfully")

	// wait forever
	select {}
}

func prepareContainerDir(url string, name string) {
	imageRef, err := download.ParseImageRef(url)
	if err != nil {
		panic(fmt.Errorf("parsing oci image ref: %w", err))
	}

	hash := imageRef.Hash()

	ociStorageDirectory := "storage"
	ociContainerDirectory := "containers"

	storagePath := path.Join(ociStorageDirectory, hash)
	containerPath := path.Join(ociContainerDirectory, name)

	err = os.RemoveAll(containerPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		panic(fmt.Errorf("removing existing container directory: %w", err))
	}
	err = os.MkdirAll(containerPath, 0755)
	if err != nil {
		panic(fmt.Errorf("creating container directory: %w", err))
	}

	err = os.CopyFS(containerPath, os.DirFS(storagePath))
	if err != nil {
		panic(fmt.Errorf("copying image to container directory: %w", err))
	}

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

	for _, layer := range manifest.Layers {
		layerDirPath := path.Join(containerPath, "layers", layer.Digest.Hex())
		err = os.MkdirAll(layerDirPath, 0755)
		if err != nil {
			panic(fmt.Errorf("creating layer directory: %w", err))
		}

		tarFile, err := os.Open(path.Join(containerPath, layer.Digest.Hex()))
		if err != nil {
			panic(fmt.Errorf("opening layer tar file: %w", err))
		}
		defer tarFile.Close()

		err = Untar(layerDirPath, tarFile)
		if err != nil {
			panic(fmt.Errorf("untarring layer tar file: %w", err))
		}

		err = os.Remove(path.Join(containerPath, layer.Digest.Hex()))
		if err != nil {
			panic(fmt.Errorf("removing layer tar file: %w", err))
		}
	}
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
