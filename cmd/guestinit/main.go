package main

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

func main() {
	fmt.Println("beanstack-guest-init: starting")

	mountAll()

	listRootfs()

	reapForever()
}

func mountAll() {
	mountOne("devtmpfs", "/dev", "devtmpfs", "")
	mountOne("proc", "/proc", "proc", "")
	mountOne("sysfs", "/sys", "sysfs", "")
	mountOne("/dev/vda", "/rootfs", "ext4", "")
}

func mountOne(source string, target string, fstype string, data string) {
	err := os.MkdirAll(target, 0o755)
	if err != nil {
		fmt.Printf("beanstack-guest-init: creating %s: %v\n", target, err)
		return
	}

	err = unix.Mount(source, target, fstype, 0, data)
	if err != nil {
		fmt.Printf("beanstack-guest-init: mounting %s on %s: %v\n", source, target, err)
		return
	}

	fmt.Printf("beanstack-guest-init: mounted %s on %s\n", source, target)
}

func listRootfs() {
	entries, err := os.ReadDir("/rootfs")
	if err != nil {
		fmt.Printf("beanstack-guest-init: reading /rootfs: %v\n", err)
		return
	}

	fmt.Printf("beanstack-guest-init: /rootfs has %d entries:", len(entries))
	for _, entry := range entries {
		fmt.Printf(" %s", entry.Name())
	}
	fmt.Println()
}

func reapForever() {
	for {
		var status unix.WaitStatus
		_, err := unix.Wait4(-1, &status, 0, nil)
		if err != nil {
			time.Sleep(time.Second)
		}
	}
}
