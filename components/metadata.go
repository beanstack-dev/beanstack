package components

type Metadata struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Version     string `yaml:"version"`

	ExportedServices []string `yaml:"exportedServices"`
}
