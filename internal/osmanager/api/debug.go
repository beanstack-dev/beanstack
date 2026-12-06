package api

import (
	"beanstack/api/osmanager"
	"beanstack/api/osmanager/osmanagerconnect"
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"strconv"

	"connectrpc.com/connect"
)

type DebugServiceServer struct {
	osmanagerconnect.UnimplementedDebugServiceHandler
}

func NewDebugServiceServer() *DebugServiceServer {
	return &DebugServiceServer{}
}

func (s *DebugServiceServer) StreamJournal(ctx context.Context, req *connect.Request[osmanager.StreamJournalRequest], stream *connect.ServerStream[osmanager.StreamJournalResponse]) error {
	args := []string{"--output=short-iso"}

	if req.Msg.Follow {
		args = append(args, "-f")
	}

	if req.Msg.Unit != "" {
		args = append(args, "-u", req.Msg.Unit)
	}

	if req.Msg.Since != "" {
		args = append(args, "--since", req.Msg.Since)
	} else {
		args = append(args, "-n", "200")
	}

	if req.Msg.Priority > 0 {
		args = append(args, "-p", strconv.Itoa(int(req.Msg.Priority)))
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
		case <-ctx.Done():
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
