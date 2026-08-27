package netdev

import (
	"fmt"
	"strings"
)

const (
	KeyLength = 10

	nicPrefix          = "nic_"
	vethHostPrefix     = "vth_"
	vethInstancePrefix = "vtc_"

	prefixLength = 4
)

func InstanceInterfaceName(index int) string {
	return fmt.Sprintf("eth%d", index)
}

func NicName(key string) string {
	return nicPrefix + key
}

func VethHostName(key string) string {
	return vethHostPrefix + key
}

func VethInstanceName(key string) string {
	return vethInstancePrefix + key
}

func KeyFromName(name string) (string, bool) {
	if len(name) != prefixLength+KeyLength {
		return "", false
	}

	switch {
	case strings.HasPrefix(name, nicPrefix),
		strings.HasPrefix(name, vethHostPrefix),
		strings.HasPrefix(name, vethInstancePrefix):
		return name[prefixLength:], true

	default:
		return "", false
	}
}
