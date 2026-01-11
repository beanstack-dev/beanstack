package main

import (
	"archive/tar"
	"beanstack/oci"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"slices"
	"syscall"

	imgspec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/opencontainers/runtime-spec/specs-go"

	"os"
	"path"
	"path/filepath"
	"strings"
)

func main() {
	runtime := oci.NewRuncRuntime("crun")
	_ = runtime.Kill("foobar", syscall.SIGKILL)
	_ = runtime.Delete("foobar")

	slog.Info("creating root fs")
	err := createRootFs("foobar", "test")
	if err != nil {
		panic(err)
	}

	slog.Info("mounting root fs")
	err = mountRootFS("foobar")
	if err != nil {
		panic(err)
	}

	slog.Info("creating bundle")
	err = createBundle("foobar")
	if err != nil {
		panic(err)
	}

	slog.Info("creating container")
	err = runtime.Create("foobar", fmt.Sprintf("/run/beanstack/bundles/%s", "foobar"))
	if err != nil {
		panic(err)
	}

	slog.Info("starting container")
	err = runtime.Start("foobar")
	if err != nil {
		panic(err)
	}

	slog.Info("getting container state")
	state, err := runtime.State("foobar")
	if err != nil {
		panic(err)
	}

	fmt.Printf("%v\n", state)
}

func createBundle(containerId string) error {
	bundlePath := fmt.Sprintf("/run/beanstack/bundles/%s", containerId)
	err := os.MkdirAll(bundlePath, 0755)
	if err != nil {
		return fmt.Errorf("creating container %s bundle directory: %w", containerId, err)
	}

	mountPoint := fmt.Sprintf(
		"/var/beanstack/rootfs/%s",
		containerId,
	)

	spec := &specs.Spec{
		Version: specs.Version,

		Root: &specs.Root{
			Path:     mountPoint,
			Readonly: true,
		},

		Mounts: make([]specs.Mount, 0),

		Process: &specs.Process{
			Terminal: false,
			Args: []string{
				"/bin/sh",
			},
			Env: []string{
				"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
			},
			Cwd: "/",
		},

		Hostname: containerId,

		Linux: &specs.Linux{
			Namespaces: []specs.LinuxNamespace{
				{Type: specs.PIDNamespace},
				{Type: specs.MountNamespace},
				{Type: specs.NetworkNamespace},
				{Type: specs.UTSNamespace},
				{Type: specs.IPCNamespace},
			},
		},
	}

	spec.Mounts = []specs.Mount{
		{
			Destination: "/proc",
			Type:        "proc",
			Source:      "proc",
		},
		{
			Destination: "/dev",
			Type:        "tmpfs",
			Source:      "tmpfs",
			Options: []string{
				"nosuid", "strictatime", "mode=755", "size=65536k",
			},
		},
		{
			Destination: "/dev/pts",
			Type:        "devpts",
			Source:      "devpts",
			Options: []string{
				"nosuid", "noexec", "newinstance",
				"ptmxmode=0666", "mode=0620", "gid=5",
			},
		},
		{
			Destination: "/sys",
			Type:        "sysfs",
			Source:      "sysfs",
			Options:     []string{"nosuid", "noexec", "nodev", "ro"},
		},
		{
			Destination: "/dev/shm",
			Type:        "tmpfs",
			Source:      "shm",
			Options: []string{
				"nosuid", "noexec", "nodev", "mode=1777", "size=65536k",
			},
		},
	}

	f, err := os.Create(filepath.Join(bundlePath, "config.json"))
	if err != nil {
		return err
	}
	defer f.Close()

	return json.NewEncoder(f).Encode(spec)
}

func mountRootFS(containerId string) error {
	image := fmt.Sprintf(
		"/var/beanstack/composefs/images/%s.erofs",
		containerId,
	)
	mountPoint := fmt.Sprintf(
		"/var/beanstack/rootfs/%s",
		containerId,
	)

	if err := os.MkdirAll(mountPoint, 0755); err != nil {
		return err
	}

	err := syscall.Mount(
		image,
		mountPoint,
		"erofs",
		syscall.MS_RDONLY,
		"",
	)
	if err != nil {
		return fmt.Errorf("mounting root fs: %w", err)
	}

	return nil
}

func createRootFs(containerId string, imageId string) error {
	err := os.MkdirAll(path.Join("/run/beanstack/oci", containerId), 0o700)
	if err != nil {
		return fmt.Errorf("creating container runtime directory: %w", err)
	}

	layerPaths, err := getLayerPaths(imageId)
	if err != nil {
		return fmt.Errorf("retrieving layers: %w", err)
	}

	layersDirectoryPath := path.Join("/run/beanstack/oci", containerId, "layers")
	_ = os.RemoveAll(layersDirectoryPath) // delete if already exists
	err = os.Mkdir(layersDirectoryPath, 0o700)
	if err != nil {
		return fmt.Errorf("creating layers directory")
	}

	var extractedPaths []string
	for i, layerPath := range layerPaths {
		target := path.Join("/run/beanstack/oci", containerId, "layers", fmt.Sprintf("%02d", i))
		err := unpackFile(layerPath, target)
		if err != nil {
			return fmt.Errorf("extracting layer: %w", err)
		}

		extractedPaths = append(extractedPaths, target)
	}

	slices.Reverse(extractedPaths)

	opts := fmt.Sprintf(
		"lowerdir=%s",
		strings.Join(extractedPaths, ":"),
	)

	overlayMount := path.Join("/run/beanstack/oci", containerId, "overlay")
	err = os.MkdirAll(overlayMount, 0o777)
	if err != nil {
		return fmt.Errorf("creating overlay mount point")
	}

	err = syscall.Mount(
		"overlay",
		overlayMount,
		"overlay",
		0,
		opts,
	)
	if err != nil {
		return fmt.Errorf("mounting overlayfs: %w", err)
	}

	err = os.MkdirAll("/var/beanstack/composefs/images", 0o777)
	if err != nil {
		return fmt.Errorf("creating images directory: %w", err)
	}

	cmd := exec.Command(
		"mkcomposefs",
		"--digest-store=/var/beanstack/composefs",
		overlayMount,
		path.Join("/var/beanstack/composefs/images", fmt.Sprintf("%s.erofs", containerId)),
	)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err = cmd.Run()
	if err != nil {
		return fmt.Errorf("creating composefs: %w", err)
	}

	return nil
}

func unpackFile(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()

	var r io.Reader = f

	// try gzip
	if gz, err := gzip.NewReader(f); err == nil {
		defer gz.Close()
		r = gz
	} else {
		// reset file offset if not gzip
		f.Seek(0, io.SeekStart)
	}

	tr := tar.NewReader(r)

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		target := filepath.Join(dst, hdr.Name)

		switch hdr.Typeflag {
		case tar.TypeDir:
			os.MkdirAll(target, os.FileMode(hdr.Mode))

		case tar.TypeReg:
			os.MkdirAll(filepath.Dir(target), 0755)
			out, err := os.OpenFile(
				target,
				os.O_CREATE|os.O_WRONLY|os.O_TRUNC,
				os.FileMode(hdr.Mode),
			)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			out.Close()

		case tar.TypeSymlink:
			os.MkdirAll(filepath.Dir(target), 0755)
			os.Symlink(hdr.Linkname, target)
		}
	}
}

func getLayerPaths(imageId string) ([]string, error) {
	ociDir := "/var/beanstack/oci"
	indexPath := path.Join(ociDir, imageId, "index.json")
	idxFile, err := os.Open(indexPath)
	if err != nil {
		return nil, err
	}
	defer idxFile.Close()

	var idx imgspec.Index
	if err := json.NewDecoder(idxFile).Decode(&idx); err != nil {
		return nil, err
	}
	if len(idx.Manifests) == 0 {
		return nil, fmt.Errorf("no manifest found")
	}

	manifestDigest := idx.Manifests[0].Digest
	hash := strings.TrimPrefix(manifestDigest.String(), "sha256:")
	manifestPath := filepath.Join(ociDir, imageId, "blobs", "sha256", hash)

	mfFile, err := os.Open(manifestPath)
	if err != nil {
		return nil, err
	}
	defer mfFile.Close()

	var mf imgspec.Manifest
	if err := json.NewDecoder(mfFile).Decode(&mf); err != nil {
		return nil, err
	}

	var layerPaths []string
	for _, l := range mf.Layers {
		layerHash := strings.TrimPrefix(l.Digest.String(), "sha256:")
		layerPaths = append(layerPaths, filepath.Join(ociDir, imageId, "blobs", "sha256", layerHash))
	}

	return layerPaths, nil
}
