package confighelper

import (
	"fmt"
	"os"
	"strings"

	"github.com/knadh/koanf/maps"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

func InitHelper(
	k *koanf.Koanf,
	prefix string,
	configFilePath string,
	c any,
	defaultSetter func() error,
) error {
	if configFilePath != "" {
		_, err := os.Stat(configFilePath)
		if err != nil {
			return fmt.Errorf("config file not found: %w", err)
		}

		err = k.Load(file.Provider(configFilePath), yaml.Parser(), koanf.WithMergeFunc(mergeLowercased))
		if err != nil {
			return fmt.Errorf("failed to load config file: %w", err)
		}
	}

	err := k.Load(env.Provider(".", env.Opt{
		Prefix: prefix,
		TransformFunc: func(k, v string) (string, any) {
			// Transform the key.
			k = strings.ReplaceAll(strings.ToLower(strings.TrimPrefix(k, prefix)), "_", ".")

			if strings.Contains(v, " ") {
				return k, strings.Split(v, " ")
			}

			return k, v
		},
	}), nil)
	if err != nil {
		return fmt.Errorf("failed to load env config: %w", err)
	}

	err = k.Unmarshal("", c)
	if err != nil {
		return fmt.Errorf("failed to unmarshal config: %w", err)
	}

	err = defaultSetter()
	if err != nil {
		return fmt.Errorf("failed to set defaults: %w", err)
	}

	return nil
}

func mergeLowercased(src, dest map[string]any) error {
	lowered, err := lowercaseKeys(src)
	if err != nil {
		return fmt.Errorf("normalizing config keys: %w", err)
	}

	maps.Merge(lowered, dest)

	return nil
}

func lowercaseKeys(m map[string]any) (map[string]any, error) {
	result := make(map[string]any, len(m))

	for key, value := range m {
		lowered := strings.ToLower(key)

		_, exists := result[lowered]
		if exists {
			return nil, fmt.Errorf("key %q is set more than once with different case", key)
		}

		nested, isMap := value.(map[string]any)
		if !isMap {
			result[lowered] = value
			continue
		}

		loweredNested, err := lowercaseKeys(nested)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}

		result[lowered] = loweredNested
	}

	return result, nil
}
