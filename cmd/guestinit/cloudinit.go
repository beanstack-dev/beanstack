package main

import (
	"beanstack/internal/guestinit/logging"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	defaultUserShell   = "/bin/sh"
	defaultFileMode    = 0o644
	firstUnreservedUid = 1000
	lastUnreservedUid  = 60000
	passwdPath         = "/etc/passwd"
	groupPath          = "/etc/group"
	shadowPath         = "/etc/shadow"
	authorizedKeysMode = 0o600
	sshDirectoryMode   = 0o700
	homeDirectoryMode  = 0o755
)

var honouredKeys = map[string]bool{
	"users":       true,
	"write_files": true,
	"runcmd":      true,
}

type cloudConfig struct {
	Users      []cloudConfigUser `yaml:"users"`
	WriteFiles []cloudConfigFile `yaml:"write_files"`
	RunCmd     []string          `yaml:"runcmd"`
}

type cloudConfigUser struct {
	Name              string   `yaml:"name"`
	Shell             string   `yaml:"shell"`
	SshAuthorizedKeys []string `yaml:"ssh_authorized_keys"`
}

type cloudConfigFile struct {
	Path        string `yaml:"path"`
	Content     string `yaml:"content"`
	Permissions string `yaml:"permissions"`
}

func parseCloudConfig(log *logging.Logger, userData string) (*cloudConfig, error) {
	var present map[string]any

	err := yaml.Unmarshal([]byte(userData), &present)
	if err != nil {
		return nil, fmt.Errorf("parsing user-data: %w", err)
	}

	for key := range present {
		if honouredKeys[key] {
			continue
		}

		log.Warnf("user-data key %q is not supported by beanstack-init and was ignored", key)
	}

	config := &cloudConfig{}

	err = yaml.Unmarshal([]byte(userData), config)
	if err != nil {
		return nil, fmt.Errorf("parsing user-data: %w", err)
	}

	return config, nil
}

func applyCloudConfig(log *logging.Logger, config *cloudConfig) {
	for _, file := range config.WriteFiles {
		err := writeFile(file)
		if err != nil {
			log.Errorf("%v", err)
			continue
		}

		log.Infof("wrote %s", file.Path)
	}

	for _, user := range config.Users {
		err := ensureUser(log, user)
		if err != nil {
			log.Errorf("%v", err)
			continue
		}

		log.Infof("installed %d key(s) for %s", len(user.SshAuthorizedKeys), user.Name)
	}
}

func writeFile(file cloudConfigFile) error {
	if file.Path == "" {
		return fmt.Errorf("write_files entry has no path")
	}

	mode := os.FileMode(defaultFileMode)
	if file.Permissions != "" {
		parsed, err := strconv.ParseUint(file.Permissions, 8, 32)
		if err != nil {
			return fmt.Errorf("parsing permissions %q for %s: %w", file.Permissions, file.Path, err)
		}

		mode = os.FileMode(parsed)
	}

	err := os.MkdirAll(path.Dir(file.Path), homeDirectoryMode)
	if err != nil {
		return fmt.Errorf("creating directory for %s: %w", file.Path, err)
	}

	err = writeFileDurable(file.Path, []byte(file.Content), mode)
	if err != nil {
		return err
	}

	return os.Chmod(file.Path, mode)
}

func ensureUser(log *logging.Logger, user cloudConfigUser) error {
	if user.Name == "" {
		return fmt.Errorf("users entry has no name")
	}

	uid, home, err := lookupUser(user.Name)
	if err != nil {
		return err
	}

	if uid < 0 {
		uid, home, err = createUser(user)
		if err != nil {
			return err
		}

		log.Infof("created user %s with uid %d", user.Name, uid)
	} else {
		log.Infof("user %s already exists with uid %d", user.Name, uid)
	}

	if len(user.SshAuthorizedKeys) == 0 {
		return nil
	}

	return writeAuthorizedKeys(home, uid, user.SshAuthorizedKeys)
}

func lookupUser(name string) (int, string, error) {
	raw, err := os.ReadFile(passwdPath)
	if err != nil {
		return -1, "", fmt.Errorf("reading %s: %w", passwdPath, err)
	}

	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 6 || fields[0] != name {
			continue
		}

		uid, err := strconv.Atoi(fields[2])
		if err != nil {
			return -1, "", fmt.Errorf("parsing uid for %s: %w", name, err)
		}

		return uid, fields[5], nil
	}

	return -1, "", nil
}

func nextFreeUid() (int, error) {
	raw, err := os.ReadFile(passwdPath)
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", passwdPath, err)
	}

	highest := firstUnreservedUid - 1

	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 3 {
			continue
		}

		uid, err := strconv.Atoi(fields[2])
		if err != nil {
			continue
		}

		if uid >= firstUnreservedUid && uid < lastUnreservedUid && uid > highest {
			highest = uid
		}
	}

	return highest + 1, nil
}

func createUser(user cloudConfigUser) (int, string, error) {
	uid, err := nextFreeUid()
	if err != nil {
		return 0, "", err
	}

	shell := user.Shell
	if shell == "" {
		shell = defaultUserShell
	}

	home := "/home/" + user.Name

	err = appendLine(groupPath, fmt.Sprintf("%s:x:%d:", user.Name, uid))
	if err != nil {
		return 0, "", err
	}

	err = appendLine(passwdPath, fmt.Sprintf("%s:x:%d:%d::%s:%s", user.Name, uid, uid, home, shell))
	if err != nil {
		return 0, "", err
	}

	err = appendLine(shadowPath, fmt.Sprintf("%s:!:::::::", user.Name))
	if err != nil {
		return 0, "", err
	}

	err = os.MkdirAll(home, homeDirectoryMode)
	if err != nil {
		return 0, "", fmt.Errorf("creating %s: %w", home, err)
	}

	err = os.Chown(home, uid, uid)
	if err != nil {
		return 0, "", fmt.Errorf("chowning %s: %w", home, err)
	}

	return uid, home, nil
}

func appendLine(filePath string, line string) error {
	file, err := os.OpenFile(filePath, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("opening %s: %w", filePath, err)
	}
	defer file.Close()

	needsNewline, err := endsMidLine(file)
	if err != nil {
		return fmt.Errorf("inspecting %s: %w", filePath, err)
	}

	prefix := ""
	if needsNewline {
		prefix = "\n"
	}

	_, err = file.Seek(0, io.SeekEnd)
	if err != nil {
		return fmt.Errorf("seeking %s: %w", filePath, err)
	}

	_, err = file.WriteString(prefix + line + "\n")
	if err != nil {
		return fmt.Errorf("appending to %s: %w", filePath, err)
	}

	err = file.Sync()
	if err != nil {
		return fmt.Errorf("syncing %s: %w", filePath, err)
	}

	return nil
}

func endsMidLine(file *os.File) (bool, error) {
	info, err := file.Stat()
	if err != nil {
		return false, err
	}

	if info.Size() == 0 {
		return false, nil
	}

	last := make([]byte, 1)

	_, err = file.ReadAt(last, info.Size()-1)
	if err != nil {
		return false, err
	}

	return last[0] != '\n', nil
}

func writeAuthorizedKeys(home string, uid int, keys []string) error {
	sshDirectory := path.Join(home, ".ssh")

	err := os.MkdirAll(sshDirectory, sshDirectoryMode)
	if err != nil {
		return fmt.Errorf("creating %s: %w", sshDirectory, err)
	}

	err = os.Chown(sshDirectory, uid, uid)
	if err != nil {
		return fmt.Errorf("chowning %s: %w", sshDirectory, err)
	}

	keysPath := path.Join(sshDirectory, "authorized_keys")

	err = writeFileDurable(keysPath, []byte(strings.Join(keys, "\n")+"\n"), authorizedKeysMode)
	if err != nil {
		return err
	}

	err = os.Chown(keysPath, uid, uid)
	if err != nil {
		return fmt.Errorf("chowning %s: %w", keysPath, err)
	}

	return os.Chmod(keysPath, authorizedKeysMode)
}
