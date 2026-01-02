package args

import (
	"flag"
	"fmt"
)

var environment string
var instanceId string

func IsProduction() bool {
	return environment == "PRODUCTION"
}

func Parse() error {
	flag.StringVar(&environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
	flag.StringVar(&instanceId, "instanceId", "", "The id of the instance.")
	flag.Parse()

	return validate()
}

func validate() error {
	if instanceId == "" {
		return fmt.Errorf("instanceId must be set")
	}

	return nil
}
