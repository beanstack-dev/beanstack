package args

import "flag"

// Environment holds the "-environment" flag shared by every beanstack binary.
type Environment struct {
	environment string
}

func (e *Environment) Register(fs *flag.FlagSet) {
	fs.StringVar(&e.environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
}

func (e *Environment) IsProduction() bool {
	return e.environment == "PRODUCTION"
}

func (e *Environment) IsDevelopment() bool {
	return !e.IsProduction()
}

// WithConfig adds the "-config" flag on top of Environment, for the (most
// common) services that load a config file. Set DefaultConfigPath before
// calling Register.
type WithConfig struct {
	Environment
	DefaultConfigPath string

	configFilePath string
}

func (c *WithConfig) Register(fs *flag.FlagSet) {
	fs.StringVar(&c.configFilePath, "config", c.DefaultConfigPath, "The path for the config file.")
	c.Environment.Register(fs)
}

func (c *WithConfig) ConfigFilePath() string {
	return c.configFilePath
}
