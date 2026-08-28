package cloudinit

import (
	"beanstack/internal/guestinit/accounts"
	"beanstack/internal/guestinit/durable"
	"beanstack/internal/guestinit/logging"
	"beanstack/internal/guestinit/seed"
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	defaultFileMode    = 0o644
	authorizedKeysMode = 0o600
	sshDirectoryMode   = 0o700
	directoryMode      = 0o755
)

var honouredKeys = map[string]bool{
	"users":       true,
	"write_files": true,
	"runcmd":      true,
}

type Config struct {
	Users      []User   `yaml:"users"`
	WriteFiles []File   `yaml:"write_files"`
	RunCmd     []string `yaml:"runcmd"`
}

type User struct {
	Name              string   `yaml:"name"`
	Shell             string   `yaml:"shell"`
	SshAuthorizedKeys []string `yaml:"ssh_authorized_keys"`
}

type File struct {
	Path        string `yaml:"path"`
	Content     string `yaml:"content"`
	Permissions string `yaml:"permissions"`
}

func Provision(base *logging.Logger, s *seed.Seed) *Config {
	log := base.Scoped("provision")

	userData, err := s.ReadFile("user-data")
	if err != nil {
		log.Errorf("%v", err)
		return &Config{}
	}

	if userData == "" {
		log.Infof("seed carries no user-data")
		return &Config{}
	}

	config, err := parseConfig(log, userData)
	if err != nil {
		log.Errorf("%v", err)
		return &Config{}
	}

	applyConfig(log, config)

	log.Infof("done")

	return config
}

func parseConfig(log *logging.Logger, userData string) (*Config, error) {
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

	config := &Config{}

	err = yaml.Unmarshal([]byte(userData), config)
	if err != nil {
		return nil, fmt.Errorf("parsing user-data: %w", err)
	}

	return config, nil
}

func applyConfig(log *logging.Logger, config *Config) {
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

func writeFile(file File) error {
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

	err := os.MkdirAll(path.Dir(file.Path), directoryMode)
	if err != nil {
		return fmt.Errorf("creating directory for %s: %w", file.Path, err)
	}

	err = durable.WriteFile(file.Path, []byte(file.Content), mode)
	if err != nil {
		return err
	}

	return os.Chmod(file.Path, mode)
}

func ensureUser(log *logging.Logger, user User) error {
	if user.Name == "" {
		return fmt.Errorf("users entry has no name")
	}

	account, err := accounts.Lookup(user.Name)
	if err != nil {
		return err
	}

	if account == nil {
		shell := user.Shell
		if shell == "" {
			shell = accounts.DefaultShell
		}

		account, err = accounts.Create(user.Name, shell)
		if err != nil {
			return err
		}

		log.Infof("created user %s with uid %d", user.Name, account.Uid)
	} else {
		log.Infof("user %s already exists with uid %d", user.Name, account.Uid)
	}

	if len(user.SshAuthorizedKeys) == 0 {
		return nil
	}

	return writeAuthorizedKeys(account.Home, account.Uid, user.SshAuthorizedKeys)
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

	err = durable.WriteFile(keysPath, []byte(strings.Join(keys, "\n")+"\n"), authorizedKeysMode)
	if err != nil {
		return err
	}

	err = os.Chown(keysPath, uid, uid)
	if err != nil {
		return fmt.Errorf("chowning %s: %w", keysPath, err)
	}

	return os.Chmod(keysPath, authorizedKeysMode)
}
