package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
)

type target struct {
	netns string
	iface string
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: xdp-pass <[netns:]iface>...")
		fmt.Println("Attaches a no-op xdp program to the specified network interfaces.")
		fmt.Println("The xdp program is automatically unloaded when this tool is stopped.")
		os.Exit(1)
	}

	targets := make([]target, 0, len(os.Args[1:]))

	for _, netnsIface := range os.Args[1:] {
		parts := strings.SplitN(netnsIface, ":", 2)
		var t target
		if len(parts) == 1 {
			t.iface = parts[0]
		} else {
			t.netns = parts[0]
			t.iface = parts[1]
		}

		targets = append(targets, t)
	}

	// Load the compiled eBPF ELF and load it into the kernel.
	var objs passthroughObjects
	if err := loadPassthroughObjects(&objs, nil); err != nil {
		fmt.Printf("Failed to load eBPF objects: %v\n", err)
		return
	}
	//goland:noinspection GoUnhandledErrorResult
	defer objs.Close()

	var closerLock sync.Mutex
	closers := make([]io.Closer, 0, len(targets))

	var wg sync.WaitGroup

	doAttach := func(t target) io.Closer {
		var fullName string
		if t.netns == "" {
			fullName = t.iface
		} else {
			fullName = t.netns + ":" + t.iface
		}
		fmt.Printf("Attaching to %s\n", fullName)

		closer := attach(t.iface, objs.Passthrough)
		if closer == nil {
			fmt.Printf("Failed to attach to %s\n", fullName)
		} else {
			fmt.Printf("Attached to %s\n", fullName)
		}
		return closer
	}

	for _, t := range targets {
		t := t
		wg.Go(func() {
			var closer io.Closer
			if t.netns == "" {
				closer = doAttach(t)
			} else {
				runInNamespace(t.netns, func() {
					closer = doAttach(t)
				})
			}

			if closer != nil {
				closerLock.Lock()
				closers = append(closers, closer)
				closerLock.Unlock()
			}
		})
	}

	wg.Wait()

	if len(closers) == 0 {
		fmt.Println("No target attached successfully, exiting")
		return
	}

	fmt.Printf("%d targets attached successfully, out of %d\n", len(closers), len(targets))

	fmt.Println("Ctrl-C to detach XDP programs and exit")

	stop := make(chan os.Signal, 5)
	signal.Notify(stop, os.Interrupt)

	<-stop

	fmt.Println("Received signal, exiting..")

	for _, closer := range closers {
		_ = closer.Close()
	}
}

func attach(ifname string, prog *ebpf.Program) io.Closer {
	iface, err := net.InterfaceByName(ifname)
	if err != nil {
		fmt.Printf("Failed to find interface %s: %s\n", ifname, err)
		return nil
	}

	// Attach count_packets to the network interface.
	attached, err := link.AttachXDP(link.XDPOptions{
		Program:   prog,
		Interface: iface.Index,
	})
	if err != nil {
		fmt.Printf("Failed to attach to %s: %s\n", ifname, err)
		return nil
	}

	return attached
}
