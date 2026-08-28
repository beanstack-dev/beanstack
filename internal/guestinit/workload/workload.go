package workload

import (
	"beanstack/internal/guestinit/accounts"
	"beanstack/internal/guestinit/logging"
	"beanstack/internal/guestinit/reaper"
	"beanstack/internal/guestinit/seed"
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

func Start(base *logging.Logger, r *reaper.Reaper, s *seed.Seed) {
	log := base.Scoped("workload")

	raw, err := s.ReadFile(ociConfigFileName)
	if err != nil {
		log.Errorf("%v", err)
		return
	}

	if raw == "" {
		log.Infof("seed carries no oci config, nothing to run")
		return
	}

	var image v1.Image

	err = json.Unmarshal([]byte(raw), &image)
	if err != nil {
		log.Errorf("parsing oci config: %v", err)
		return
	}

	argv := make([]string, 0, len(image.Config.Entrypoint)+len(image.Config.Cmd))
	argv = append(argv, image.Config.Entrypoint...)
	argv = append(argv, image.Config.Cmd...)

	if len(argv) == 0 {
		log.Infof("oci config declares no entrypoint or cmd, nothing to run")
		return
	}

	credential, err := resolveWorkloadUser(image.Config.User)
	if err != nil {
		log.Errorf("%v", err)
		return
	}

	attr := &syscall.ProcAttr{
		Dir:   workloadCwd(image.Config.WorkingDir),
		Env:   workloadEnv(image.Config.Env),
		Files: []uintptr{0, 1, 2},
		Sys:   &syscall.SysProcAttr{Credential: credential},
	}

	pid, done, err := r.SpawnWith(argv, attr)
	if err != nil {
		log.Errorf("%v", err)
		return
	}

	log.Infof("started %v as pid %d", argv, pid)

	status := <-done

	log.Infof("%s", reaper.DescribeStatus(status))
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

	uid, gid, err := resolveUser(name)
	if err != nil {
		return nil, err
	}

	if hasGroup {
		gid, err = strconv.Atoi(group)
		if err != nil {
			return nil, fmt.Errorf("oci config group %q is not numeric", group)
		}
	}

	return &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}, nil
}

func resolveUser(name string) (int, int, error) {
	numeric, err := strconv.Atoi(name)
	if err == nil {
		return numeric, numeric, nil
	}

	account, err := accounts.Lookup(name)
	if err != nil {
		return 0, 0, fmt.Errorf("resolving oci config user %q: %w", name, err)
	}

	if account == nil {
		return 0, 0, fmt.Errorf("oci config user %q does not exist in the guest", name)
	}

	return account.Uid, account.Gid, nil
}
