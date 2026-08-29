package compose

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func parseOk(t *testing.T, raw string) (*File, []string) {
	t.Helper()

	var warnings []string
	file, err := Parse(func(format string, args ...any) {
		warnings = append(warnings, fmt.Sprintf(format, args...))
	}, []byte(raw))
	require.NoError(t, err)

	return file, warnings
}

func TestMinimalService(t *testing.T) {
	file, warnings := parseOk(t, `
services:
  web:
    image: nginx
`)

	assert.Empty(t, warnings)
	require.Contains(t, file.Services, "web")
	assert.Equal(t, "nginx", file.Services["web"].Image)
}

func TestServiceWithoutImageIsAnError(t *testing.T) {
	_, err := Parse(func(string, ...any) {}, []byte("services:\n  web: {}\n"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "image is required")
}

func TestCommandFormsAndEnvironmentForms(t *testing.T) {
	file, _ := parseOk(t, `
services:
  a:
    image: x
    command: sleep 3600
    environment:
      FOO: bar
  b:
    image: x
    command: ["sleep", "3600"]
    environment:
      - FOO=bar
`)

	assert.Equal(t, []string{"sleep", "3600"}, file.Services["a"].Command)
	assert.Equal(t, []string{"sleep", "3600"}, file.Services["b"].Command)
	assert.Equal(t, map[string]string{"FOO": "bar"}, file.Services["a"].Environment)
	assert.Equal(t, map[string]string{"FOO": "bar"}, file.Services["b"].Environment)
}

func TestQuotedCommandStringIsRejected(t *testing.T) {
	_, err := Parse(func(string, ...any) {}, []byte(`
services:
  a:
    image: x
    command: sh -c "sleep 3600"
`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "list form")
}

func TestUnknownKeysWarnAndExtensionsAreSilent(t *testing.T) {
	_, warnings := parseOk(t, `
x-anchor: whatever
services:
  web:
    image: x
    ports:
      - "8080:80"
    x-custom: 1
`)

	require.Len(t, warnings, 1)
	assert.Contains(t, warnings[0], "services.web.ports")
}

func TestBindMountsAreRejected(t *testing.T) {
	_, err := Parse(func(string, ...any) {}, []byte(`
services:
  web:
    image: x
    volumes:
      - ./data:/data
`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bind mount")
}

func TestDeployResourceLimits(t *testing.T) {
	file, _ := parseOk(t, `
services:
  web:
    image: x
    deploy:
      resources:
        limits:
          cpus: "1.5"
          memory: 256M
`)

	assert.EqualValues(t, 2, file.Services["web"].Cpus)
	assert.Equal(t, "256M", file.Services["web"].Memory)
}

func TestDependsOnForms(t *testing.T) {
	file, warnings := parseOk(t, `
services:
  a:
    image: x
    depends_on:
      - b
  b:
    image: x
    depends_on:
      c:
        condition: service_healthy
  c:
    image: x
`)

	assert.Equal(t, []string{"b"}, file.Services["a"].DependsOn)
	assert.Equal(t, []string{"c"}, file.Services["b"].DependsOn)
	require.Len(t, warnings, 1)
	assert.Contains(t, warnings[0], "service_healthy")
}

func TestServiceOrderFollowsDependencies(t *testing.T) {
	file, _ := parseOk(t, `
services:
  web:
    image: x
    depends_on: [db, cache]
  db:
    image: x
  cache:
    image: x
    depends_on: [db]
`)

	project, err := NewProject("p", "compose.yml", file)
	require.NoError(t, err)

	order, err := project.ServiceOrder()
	require.NoError(t, err)
	assert.Equal(t, []string{"db", "cache", "web"}, order)
}

func TestDependencyCycleIsAnError(t *testing.T) {
	file, _ := parseOk(t, `
services:
  a:
    image: x
    depends_on: [b]
  b:
    image: x
    depends_on: [a]
`)

	project, err := NewProject("p", "compose.yml", file)
	require.NoError(t, err)

	_, err = project.ServiceOrder()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cycle")
}

func TestExternalResourcesKeepTheirNames(t *testing.T) {
	file, _ := parseOk(t, `
services:
  web:
    image: x
    networks: [shared]
networks:
  shared:
    external: true
    name: corp-net
`)

	project, err := NewProject("p", "compose.yml", file)
	require.NoError(t, err)

	name, external, err := project.NetworkName("shared")
	require.NoError(t, err)
	assert.True(t, external)
	assert.Equal(t, "corp-net", name)
}

func TestImageRefNormalization(t *testing.T) {
	assert.Equal(t, "docker.io/library/nginx:latest", normalizeImageRef("nginx"))
	assert.Equal(t, "docker.io/library/nginx:1.25", normalizeImageRef("nginx:1.25"))
	assert.Equal(t, "docker.io/gwenya/tool:latest", normalizeImageRef("gwenya/tool"))
	assert.Equal(t, "ghcr.io/org/app:v1", normalizeImageRef("ghcr.io/org/app:v1"))
}

func TestNextFreeSubnetSkipsUsedOnes(t *testing.T) {
	subnet, err := nextFreeSubnet([]string{"10.128.0.0/24", "10.128.1.0/24", "10.66.0.0/24"})
	require.NoError(t, err)
	assert.Equal(t, "10.128.2.0/24", subnet)

	subnet, err = nextFreeSubnet([]string{"10.128.0.0/16"})
	require.Error(t, err)
}
