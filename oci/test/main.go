package main

import (
	"beanstack/internal/utils/shutdown"
	"beanstack/oci"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"syscall"

	"github.com/opencontainers/runtime-spec/specs-go"
	"go.podman.io/image/v5/signature"
	imageStorage "go.podman.io/image/v5/storage"
	"go.podman.io/image/v5/transports/alltransports"
	"go.podman.io/storage"
	"go.podman.io/storage/pkg/reexec"

	"os"
	"path/filepath"

	"go.podman.io/image/v5/copy"
)

func main() {
	if reexec.Init() {
		return
	}
	slog.Info("Downloading image")
	defaultPolicy, err := signature.DefaultPolicy(nil)
	if err != nil {
		panic(fmt.Errorf("getting default policy: %w", err))
	}

	policyContext, err := signature.NewPolicyContext(defaultPolicy)
	if err != nil {
		panic(fmt.Errorf("creating policy context: %w", err))
	}

	image := "quay.io/podman/stable:latest"
	srcRef, err := alltransports.ParseImageName("docker://" + image)
	if err != nil {
		panic(fmt.Errorf("parsing image name: %w", err))
	}

	storeOpts := storage.StoreOptions{
		GraphRoot: "/var/beanstack/oci" + "/graph", // e.g. /var/lib/containers/storage
		RunRoot:   "/var/beanstack/oci" + "/run",   // e.g. /run/containers/storage
	}

	store, err := storage.GetStore(storeOpts)
	if err != nil {
		panic(fmt.Errorf("opening storage: %w", err))
	}

	destRef, err := imageStorage.Transport.ParseStoreReference(store, image)
	if err != nil {
		panic(fmt.Errorf("parsing storage reference: %w", err))
	}

	_, err = copy.Image(context.TODO(), policyContext, destRef, srcRef, &copy.Options{})
	if err != nil {
		panic(fmt.Errorf("downloading oci image: %w", err))
	}

	runtime := oci.NewRuncRuntime("crun")

	_ = runtime.Kill("foobar", syscall.SIGKILL)
	_ = runtime.Delete("foobar")

	layers, _ := store.Layers()

	for _, l := range layers {
		_, _ = store.Unmount(l.ID, true)
		_ = store.DeleteLayer(l.ID)
	}

	slog.Info("creating root fs")
	mountPoint, _, err := createRootFs(store, "foobar", image)
	if err != nil {
		panic(err)
	}

	slog.Info("creating bundle")
	err = createBundle("foobar", mountPoint)
	if err != nil {
		panic(err)
	}

	slog.Info("creating container")
	err = runtime.Create("foobar", fmt.Sprintf("/run/beanstack/bundles/%s", "foobar"))
	if err != nil {
		panic(err)
	}

	slog.Info("starting container")
	err = runtime.Start("foobar", true)
	if err != nil {
		panic(err)
	}

	slog.Info("getting container state")
	state, err := runtime.State("foobar")
	if err != nil {
		panic(err)
	}

	fmt.Printf("%v\n", state)

	shutdown.Wait(nil)
}

func createRootFs(store storage.Store, containerID, imageName string) (string, string, error) {
	img, err := store.Image(imageName)
	if err != nil {
		return "", "", err
	}

	layer, err := store.CreateLayer(
		containerID,
		img.TopLayer,
		nil,
		"",
		false,
		nil,
	)
	if err != nil {
		return "", "", err
	}

	mountpoint, err := store.Mount(layer.ID, "")
	if err != nil {
		return "", "", err
	}

	// we don't do anything with the layerid yet, but we need to unmount it if we delete the container and delete it via the store
	return mountpoint, layer.ID, nil
}

func createBundle(containerId, rootfs string) error {
	bundlePath := fmt.Sprintf("/run/beanstack/bundles/%s", containerId)
	if err := os.MkdirAll(bundlePath, 0755); err != nil {
		return err
	}

	spec := &specs.Spec{
		Version: specs.Version,

		Root: &specs.Root{
			Path:     rootfs, // ← storage mount
			Readonly: false,
		},

		Process: &specs.Process{
			Args: []string{"sleep", "infinity"},
			Cwd:  "/",
			Env: []string{
				"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
			},
		},

		Linux: &specs.Linux{
			Namespaces: []specs.LinuxNamespace{
				{Type: specs.PIDNamespace},
				{Type: specs.MountNamespace},
				{Type: specs.NetworkNamespace},
				{Type: specs.UTSNamespace},
				{Type: specs.IPCNamespace},
			},
		},

		Mounts: []specs.Mount{
			{Destination: "/proc", Type: "proc", Source: "proc"},
			{Destination: "/sys", Type: "sysfs", Source: "sysfs", Options: []string{"ro"}},
		},
	}

	f, err := os.Create(filepath.Join(bundlePath, "config.json"))
	if err != nil {
		return err
	}
	defer f.Close()

	return json.NewEncoder(f).Encode(spec)
}
