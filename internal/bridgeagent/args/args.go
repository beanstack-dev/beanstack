package args

import (
	"errors"
	"flag"
)

var environment string
var networkNamespace string
var user string
var group string
var vni int
var agentSocketPath string

func IsProduction() bool {
	return environment == "PRODUCTION"
}

func NetworkNamespace() string {
	return networkNamespace
}

func User() string {
	return user
}

func Group() string {
	return group
}

func Vni() int {
	return vni
}

func AgentSocketPath() string {
	return agentSocketPath
}

func Parse() error {
	flag.StringVar(&environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
	flag.StringVar(&networkNamespace, "netns", "", "Path to a network namespace to enter")
	flag.StringVar(&user, "user", "", "The name of the user to switch to")
	flag.StringVar(&group, "group", "", "The name of the group to switch to")
	flag.IntVar(&vni, "vni", -1, "The virtual network id (for querying metadata)")
	flag.StringVar(&agentSocketPath, "agent-sock", "", "Path to the beanstack agent socket (for querying metadata, dhcp and dns information)")
	flag.Parse()

	return validate()
}

func validate() error {
	if NetworkNamespace() == "" {
		return errors.New("missing netns")
	}

	if User() == "" {
		return errors.New("missing user")
	}

	if Group() == "" {
		return errors.New("missing group")
	}

	if Vni() == -1 {
		return errors.New("missing vni")
	}

	if AgentSocketPath() == "" {
		return errors.New("missing agent-sock")
	}

	return nil
}
