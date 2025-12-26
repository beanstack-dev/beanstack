package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"strconv"
	"syscall"

	"beanstack/internal/bridgeagent/args"
	"beanstack/internal/utils/logging"
	"beanstack/internal/utils/shutdown"

	"github.com/mdlayher/sdnotify"
	"golang.org/x/sys/unix"
)

func main() {
	notifier, err := sdnotify.New()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		panic(err) // TODO: handle better?
	}

	//goland:noinspection GoUnhandledErrorResult
	defer notifier.Close()

	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	argsErr := args.Parse()
	logging.Init(args.IsProduction())

	if argsErr != nil {
		logging.Logger.Panicf("failed to parse args: %v", argsErr)
	}

	logging.Logger.Info("starting beanstack bridge agent")

	logging.Logger.Infof("entering network namespace %s", args.NetworkNamespace())
	err = setNetworkNs(args.NetworkNamespace())
	if err != nil {
		logging.Logger.Panicf("failed to enter network namespace: %v", err)
	}

	addr80 := ":80"
	addr443 := ":443"
	addr53 := ":53"
	addr67 := ":67"

	tcp80, err := net.Listen("tcp4", addr80)
	if err != nil {
		logging.Logger.Panicf("failed to open tcp socket on %s: %v", addr80, err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer tcp80.Close()

	tcp443, err := net.Listen("tcp4", addr443)
	if err != nil {
		logging.Logger.Panicf("failed to open tcp socket on %s: %v", addr443, err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer tcp443.Close()

	udp53, err := net.ListenPacket("udp4", addr53)
	if err != nil {
		logging.Logger.Panicf("failed to open udp socket on %s: %v", addr53, err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer udp53.Close()

	udp67, err := net.ListenPacket("udp4", addr67)
	if err != nil {
		logging.Logger.Panicf("failed to open udp socket on %s: %v", addr67, err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer udp67.Close()

	err = dropPrivileges(args.User(), args.Group())
	if err != nil {
		logging.Logger.Fatalf("failed to drop privileges: %v", err)
	}

	// make sure we absolutely never run as root

	if os.Getuid() == 0 {
		panic("uid was not successfully changed")
	}

	if os.Getgid() == 0 {
		panic("gid was not successfully changed")
	}

	// TODO: start dhcp, dns and metadata agent

	err = notifier.Notify("READY=1")
	if err != nil {
		panic(err) // TODO: handle better?
	}

	shutdown.Wait(cancel)
}

func dropPrivileges(username string, groupname string) error {
	userRecord, err := user.Lookup(username)
	if err != nil {
		return fmt.Errorf("looking up user %q: %w", username, err)
	}

	uid, err := strconv.ParseInt(userRecord.Uid, 10, 31)
	if err != nil {
		return fmt.Errorf("parsing uid %q: %w", userRecord.Uid, err)
	}

	groupRecord, err := user.LookupGroup(groupname)
	if err != nil {
		return fmt.Errorf("looking up group %q: %w", groupname, err)
	}

	gid, err := strconv.ParseInt(groupRecord.Gid, 10, 31)
	if err != nil {
		return fmt.Errorf("parsing gid %q: %w", groupRecord.Gid, err)
	}

	err = unix.Setuid(int(uid))
	if err != nil {
		return fmt.Errorf("switching to uid %d: %w", uid, err)
	}

	err = unix.Setgid(int(gid))
	if err != nil {
		return fmt.Errorf("switching to gid %d: %w", gid, err)
	}

	return nil
}

func setNetworkNs(path string) error {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("opening netns path: %w", err)
	}

	_, _, errno := syscall.AllThreadsSyscall(unix.SYS_SETNS, uintptr(fd), uintptr(unix.CLONE_NEWNET), 0)
	if errno != 0 {
		return fmt.Errorf("calling nsenter: %w", err)
	}

	return nil
}
