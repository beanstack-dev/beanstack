package args

import "flag"

var environment string

func IsProduction() bool {
	return environment == "PRODUCTION"
}

func Parse() {
	flag.StringVar(&environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
	flag.Parse()
}
