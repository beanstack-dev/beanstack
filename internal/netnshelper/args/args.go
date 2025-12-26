package args

import (
	"flag"
	"fmt"
	"net"
	"os"
	"strings"
)

var environment string
var netnsPath string
var vethOutsideName string
var addresses []*net.IPNet
var addressesStr string
var delete bool

func IsProduction() bool {
	return environment == "PRODUCTION"
}

func NetnsPath() string {
	return netnsPath
}

func VethOutsideName() string {
	return vethOutsideName
}

func Addresses() []*net.IPNet {
	return addresses
}

func Delete() bool {
	return delete
}

func Parse() {
	flag.StringVar(&environment, "environment", "PRODUCTION", "The environment that this application is running in (can be PRODUCTION or DEVELOPMENT).")
	flag.StringVar(&netnsPath, "netns-path", "", "The path to mount the network namespace to, or which an existing network namespace is mounted at. Parent directory must exist.")
	flag.StringVar(&vethOutsideName, "veth-name", "", "The name for the veth peer in the main namespace.")
	flag.StringVar(&addressesStr, "addresses", "", "Comma-separated list of addresses to assign to the veth inside the namespace.")
	flag.BoolVar(&delete, "delete", false, "Delete the network namespace and veth.")
	flag.Parse()

	err := validate()
	if err != nil {
		fmt.Println(err.Error())
		flag.Usage()
		os.Exit(1)
	}
}

func validate() error {
	if netnsPath == "" {
		return fmt.Errorf("netns-path is required")
	}

	if !delete {
		if vethOutsideName == "" {
			return fmt.Errorf("veth-name is required")
		}

		addrStrings := strings.Split(addressesStr, ",")

		for _, addrStr := range addrStrings {
			ip, ipnet, err := net.ParseCIDR(addrStr)
			if err != nil {
				return fmt.Errorf("invalid address: %s: %w", addrStr, err)
			}

			ipnet.IP = ip

			addresses = append(addresses, ipnet)
		}
	}

	return nil
}
