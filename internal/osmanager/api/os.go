package api

import (
	"beanstack/api/osmanager"
	"beanstack/api/osmanager/osmanagerconnect"
	"beanstack/internal/shared/logging"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var osReleasePaths = []string{"/etc/os-release", "/usr/lib/os-release"}

type OsServiceServer struct {
	osmanagerconnect.UnimplementedOsServiceHandler
}

func NewOsServiceServer() *OsServiceServer {
	return &OsServiceServer{}
}

func (s *OsServiceServer) GetOsInfo(context.Context, *connect.Request[osmanager.GetOsInfoRequest]) (*connect.Response[osmanager.GetOsInfoResponse], error) {
	osRelease, err := readOsRelease()
	if err != nil {
		return nil, fmt.Errorf("reading os-release: %w", err)
	}

	version := osRelease["IMAGE_VERSION"]
	if version == "" {
		return nil, status.Error(codes.FailedPrecondition, "os-release does not set IMAGE_VERSION, so this is not a beanstack-os image")
	}

	return connect.NewResponse(&osmanager.GetOsInfoResponse{
		Version: version,
	}), nil
}

func readOsRelease() (map[string]string, error) {
	for _, path := range osReleasePaths {
		file, err := os.Open(path) //nolint:gosec // Callers pass the fixed os-release paths.
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			return nil, fmt.Errorf("opening %s: %w", path, err)
		}

		defer logging.CloseAndLog(context.Background(), file, "os-release file")

		values, err := parseOsRelease(file)
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", path, err)
		}

		return values, nil
	}

	return nil, fmt.Errorf("none of %s exists", strings.Join(osReleasePaths, ", "))
}

func parseOsRelease(reader io.Reader) (map[string]string, error) {
	values := map[string]string{}

	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, rawValue, found := strings.Cut(line, "=")
		if !found {
			return nil, fmt.Errorf("line %q is not an assignment", line)
		}

		value, err := unquoteOsReleaseValue(rawValue)
		if err != nil {
			return nil, fmt.Errorf("value of %s: %w", key, err)
		}

		values[key] = value
	}

	err := scanner.Err()
	if err != nil {
		return nil, fmt.Errorf("reading lines: %w", err)
	}

	return values, nil
}

func unquoteOsReleaseValue(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}

	quote := raw[0]
	if quote != '"' && quote != '\'' {
		return raw, nil
	}

	if len(raw) < 2 || raw[len(raw)-1] != quote {
		return "", fmt.Errorf("unterminated quote in %q", raw)
	}

	inner := raw[1 : len(raw)-1]
	if quote == '\'' {
		return inner, nil
	}

	var unescaped strings.Builder

	for i := 0; i < len(inner); i++ {
		if inner[i] == '\\' && i+1 < len(inner) && strings.IndexByte("$\"\\`", inner[i+1]) >= 0 {
			i++
		}

		unescaped.WriteByte(inner[i])
	}

	return unescaped.String(), nil
}
