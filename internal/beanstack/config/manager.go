package config

import (
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/shared/logging"
	"fmt"
	"os"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

type config struct {
	Profiles profiles `yaml:"profiles"`
}

type profiles struct {
	Current  string             `yaml:"current"`
	Profiles map[string]Profile `yaml:"profiles"`
}

type Profile struct {
	Endpoint string `yaml:"endpoint"`
}

func NormalizeEndpoint(endpoint string) string {
	return strings.TrimPrefix(endpoint, "tcp://")
}

func NewProfile(endpoint string) Profile {
	return Profile{Endpoint: NormalizeEndpoint(endpoint)}
}

type Manager struct {
	config config
}

func NewManager() *Manager {
	c := readConfig()

	return &Manager{
		config: c,
	}
}

func (m *Manager) ListProfiles() map[string]Profile {
	return m.config.Profiles.Profiles
}

func (m *Manager) GetProfile(name string) (Profile, bool) {
	profile, ok := m.config.Profiles.Profiles[name]
	return profile, ok
}

func (m *Manager) GetCurrentProfile() (string, Profile, error) {
	currentProfile := m.config.Profiles.Current
	if commands.GlobalFlags.Profile != "" {
		currentProfile = commands.GlobalFlags.Profile
	}

	if currentProfile == "" {
		return "", Profile{}, fmt.Errorf("no profile configured, run 'beanstack profile add' or 'beanstack profile discover' to create one")
	}

	profile, ok := m.GetProfile(currentProfile)
	if !ok {
		return "", Profile{}, fmt.Errorf("profile %q not found, run 'beanstack profile list' to see configured profiles", currentProfile)
	}

	return currentProfile, profile, nil
}

func (m *Manager) AddProfile(name string, profile Profile, force bool) error {
	if name == "" {
		return fmt.Errorf("profile name cannot be empty")
	}

	_, ok := m.config.Profiles.Profiles[name]
	if ok && !force {
		return fmt.Errorf("profile %q already exists", name)
	}

	m.config.Profiles.Profiles[name] = profile

	err := m.Save()
	if err != nil {
		return fmt.Errorf("saving config: %w", err)
	}

	return nil
}

func (m *Manager) RemoveProfile(name string) error {
	if name == "" {
		return fmt.Errorf("profile name cannot be empty")
	}

	_, ok := m.config.Profiles.Profiles[name]
	if !ok {
		return nil
	}

	delete(m.config.Profiles.Profiles, name)

	err := m.Save()
	if err != nil {
		return fmt.Errorf("saving config: %w", err)
	}

	return nil
}

func (m *Manager) SetCurrentProfile(name string) error {
	_, ok := m.config.Profiles.Profiles[name]
	if !ok {
		return fmt.Errorf("profile %q not found", name)
	}

	m.config.Profiles.Current = name

	err := m.Save()
	if err != nil {
		return fmt.Errorf("saving config: %w", err)
	}

	return nil
}

func (m *Manager) Save() error {
	cPath := configPath()

	err := os.MkdirAll(path.Dir(cPath), 0o700)
	if err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}

	configBytes, err := yaml.Marshal(m.config)
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}

	err = os.WriteFile(cPath, configBytes, 0o600)
	if err != nil {
		return fmt.Errorf("writing config file: %w", err)
	}

	return nil
}

func (m *Manager) Rename(currentName string, newName string) error {
	if newName == "" {
		return fmt.Errorf("profile name cannot be empty")
	}

	if newName == currentName {
		return nil
	}

	_, ok := m.config.Profiles.Profiles[currentName]
	if !ok {
		return fmt.Errorf("profile %q not found", currentName)
	}

	_, ok = m.config.Profiles.Profiles[newName]
	if ok {
		return fmt.Errorf("profile %q already exists", newName)
	}

	m.config.Profiles.Profiles[newName] = m.config.Profiles.Profiles[currentName]
	delete(m.config.Profiles.Profiles, currentName)

	err := m.Save()
	if err != nil {
		return fmt.Errorf("saving config: %w", err)
	}

	return nil
}

func readConfig() config {
	c := config{
		Profiles: profiles{
			Profiles: make(map[string]Profile),
		},
	}

	cPath := configPath()

	configBytes, err := os.ReadFile(cPath) //nolint:gosec // The path is the user's own configuration file.
	if os.IsNotExist(err) {
		return c
	} else if err != nil {
		logging.Logger.Panicf("reading config file: %v", err)
	}

	err = yaml.Unmarshal(configBytes, &c)
	if err != nil {
		logging.Logger.Fatalf("unmarshaling config file %s: %v", cPath, err)
	}

	if c.Profiles.Profiles == nil {
		c.Profiles.Profiles = make(map[string]Profile)
	}

	return c
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		logging.Logger.Panicf("getting user config dir: %v", err)
	}

	return path.Join(dir, "beanstack", "profiles.yaml")
}
