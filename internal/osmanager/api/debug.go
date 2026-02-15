package api

import (
	"beanstack/api/osmanager"
	"bufio"
	"fmt"
	"os/exec"
	"strconv"

	"google.golang.org/grpc"
)

type DebugServiceServer struct {
	osmanager.UnimplementedDebugServiceServer
}

func NewDebugServiceServer() *DebugServiceServer {
	return &DebugServiceServer{}
}

func (s *DebugServiceServer) StreamJournal(req *osmanager.StreamJournalRequest, stream grpc.ServerStreamingServer[osmanager.StreamJournalResponse]) error {
	args := []string{"--output=short-iso"}

	if req.Follow {
		args = append(args, "-f")
	}

	if req.Unit != "" {
		args = append(args, "-u", req.Unit)
	}

	if req.Since != "" {
		args = append(args, "--since", req.Since)
	} else {
		args = append(args, "-n", "200")
	}

	if req.Priority > 0 {
		args = append(args, "-p", strconv.Itoa(int(req.Priority)))
	}

	cmd := exec.Command("journalctl", args...)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("getting stdout pipe: %w", err)
	}

	err = cmd.Start()
	if err != nil {
		return fmt.Errorf("starting journalctl: %w", err)
	}

	scanner := bufio.NewScanner(stdout)

	for scanner.Scan() {
		select {
		case <-stream.Context().Done():
			_ = cmd.Process.Kill()
			return nil
		default:
			line := scanner.Text()

			err := stream.Send(&osmanager.StreamJournalResponse{Line: line})
			if err != nil {
				_ = cmd.Process.Kill()
				return fmt.Errorf("sending journalctl line: %w", err)
			}
		}
	}

	_ = cmd.Wait()

	err = scanner.Err()
	if err != nil {
		return fmt.Errorf("reading journalctl output: %w", err)
	}

	return nil
}
