package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"syscall"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

const (
	ociConfigFileName   = "beanstack-oci-config"
	defaultWorkloadCwd  = "/"
	defaultWorkloadPath = "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
)

func startWorkload(r *reaper) {
	raw, err := readSeedFile(ociConfigFileName)
	if err != nil {
		logf("workload: %v", err)
		return
	}

	if raw == "" {
		logf("workload: seed carries no oci config, nothing to run")
		return
	}

	var image v1.Image

	err = json.Unmarshal([]byte(raw), &image)
	if err != nil {
		logf("workload: parsing oci config: %v", err)
		return
	}

	argv := make([]string, 0, len(image.Config.Entrypoint)+len(image.Config.Cmd))
	argv = append(argv, image.Config.Entrypoint...)
	argv = append(argv, image.Config.Cmd...)

	if len(argv) == 0 {
		logf("workload: oci config declares no entrypoint or cmd, nothing to run")
		return
	}

	credential, err := resolveWorkloadUser(image.Config.User)
	if err != nil {
		logf("workload: %v", err)
		return
	}

	attr := &syscall.ProcAttr{
		Dir:   workloadCwd(image.Config.WorkingDir),
		Env:   workloadEnv(image.Config.Env),
		Files: []uintptr{0, 1, 2},
		Sys:   &syscall.SysProcAttr{Credential: credential},
	}

	pid, done, err := r.spawnWith(argv, attr)
	if err != nil {
		logf("workload: %v", err)
		return
	}

	logf("workload: started %v as pid %d", argv, pid)

	status := <-done

	logf("workload: %s", describeStatus(status))
}

func workloadCwd(workingDir string) string {
	if workingDir == "" {
		return defaultWorkloadCwd
	}

	return workingDir
}

func workloadEnv(env []string) []string {
	if len(env) == 0 {
		return []string{defaultWorkloadPath}
	}

	return env
}

func resolveWorkloadUser(user string) (*syscall.Credential, error) {
	if user == "" {
		return &syscall.Credential{Uid: 0, Gid: 0}, nil
	}

	name, group, hasGroup := strings.Cut(user, ":")

	uid, err := resolveUid(name)
	if err != nil {
		return nil, err
	}

	gid := uid

	if hasGroup {
		gid, err = strconv.Atoi(group)
		if err != nil {
			return nil, fmt.Errorf("oci config group %q is not numeric", group)
		}
	}

	return &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}, nil
}

func resolveUid(name string) (int, error) {
	numeric, err := strconv.Atoi(name)
	if err == nil {
		return numeric, nil
	}

	uid, _, err := lookupUser(name)
	if err != nil {
		return 0, fmt.Errorf("resolving oci config user %q: %w", name, err)
	}

	if uid < 0 {
		return 0, fmt.Errorf("oci config user %q does not exist in the guest", name)
	}

	return uid, nil
}
