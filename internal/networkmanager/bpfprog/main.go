package main

import (
	"log"
	"net"
	"os"
	"os/signal"

	"github.com/cilium/ebpf/link"
)

func main() {
	// Load the compiled eBPF ELF and load it into the kernel.
	var objs proxyObjects
	if err := loadProxyObjects(&objs, nil); err != nil {
		log.Fatal("Loading eBPF objects:", err)
	}
	defer objs.Close()

	ifname := "test-a" // Change this to an interface on your machine.
	iface, err := net.InterfaceByName(ifname)
	if err != nil {
		log.Fatalf("Getting interface %s: %s", ifname, err)
	}

	// Attach count_packets to the network interface.
	xdpLink, err := link.AttachXDP(link.XDPOptions{
		Program:   objs.RedirectToMetadataService,
		Interface: iface.Index,
	})
	if err != nil {
		log.Fatal("Attaching XDP:", err)
	}
	defer xdpLink.Close()

	log.Println("attached")

	stop := make(chan os.Signal, 5)
	signal.Notify(stop, os.Interrupt)

	<-stop

	log.Print("Received signal, exiting..")
}
