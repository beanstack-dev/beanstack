package commands

import "fmt"

var GlobalFlags globalFlags

type globalFlags struct {
	OutputFormat string
	NodeAddress  string
	NodePort     int
}

func (g globalFlags) GetNodeAddress() string {
	return fmt.Sprintf("%s:%d", g.NodeAddress, g.NodePort)
}
