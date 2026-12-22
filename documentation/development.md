# Development

How to run beanstack from a working copy, the code rules, and the test layers.

## Set up

The tools and the Nix shell are listed in the [README](../README.md#development). `just` lists the recipes.

Run `just ci` before pushing. The `ci` job in `.github/workflows/ci.yaml` runs `just ci` in the Nix shell. The API tests and the end-to-end tests run in the separate `api` and `e2e` jobs; `just ci` does not include them, since the end-to-end tests need a running node. On pull requests, CI also runs mutation testing and writes the result to the run summary. Fuzzing is manual. See [Tests](#tests).

The Nix shell installs a pre-commit hook that runs `just test`, `just lint`, `just terraform::lint`, `just arch`, `reuse lint` and gitleaks on the staged changes. Fix what it reports; don't bypass it with `--no-verify`.

## Run beanstack locally

The development machine is a single-node cluster running beanstack as systemd units. Run all four recipes, in this order:

```sh
just dev::build
just dev::down
just dev::install
just dev::start
```

- `dev::build`: builds every binary and the guest initramfs into `build/` with Podman.
- `dev::down`: stops the node and deletes its state: the agent database, `node.yaml`, instances, images and volumes.
- `dev::install`: installs `build/`, the units from `systemd/` and the configs from `cmd/*/config.yaml` to `/usr/local` and `/etc/beanstack`.
- `dev::start`: starts rqlite, NATS and Grafana with Podman Compose, starts the units and joins the node to the control plane.

The recipes use `sudo`. Don't restart individual services instead: a restarted agent keeps its old database, whose schema may not match the code.

`compose.yaml` defines the control plane's dependencies. Grafana (port 3000) receives traces and metrics from the services over OpenTelemetry. `just dev::stop` stops the services and keeps the node's state.

SELinux runs in permissive mode on the development machine, because microVMs don't start under enforcing yet. Check SELinux first on any unexplained permission error.

## Code rules

`just lint` (configured in `.golangci.yml`) and `just arch` enforce most of these rules, so `just ci` and the pre-commit hook fail on violations.

### Imports

`arch-go.yml` defines the allowed imports. A component in `internal/<component>` imports only its own packages, `api/`, `internal/shared/` and `internal/utils/`. `api/` imports no service code, and no package under `cmd/` imports another. Every package must match a rule, so a new top-level directory or component needs its rule in the same commit.

A type needed by two components goes in `internal/shared/`, or each component declares its own. arch-go loads packages like `go build`, so imports in test files and build-tagged files are not checked.

### Comments

No comments in code; decisions that need explanation go in the documentation. Three exceptions:

- `// arrange`, `// act` and `// assert` in unit tests.
- One `#` comment above each request in a Hurl file, naming the test. Hurl has no other way to name an entry.
- `//nolint:<linter> // <reason>` on the flagged line, for a finding that is correct by design: one linter, a one-clause reason. Real findings are fixed.

### Time and randomness

Outside tests, don't call `crypto/rand`, `time.Now`, `time.Since` or `time.Until`. Inject a `clock.Service` ([go-clock](https://github.com/The127/go-clock)) or `random.Service` ([go-random](https://github.com/The127/go-random)). Services using dependency injection take the clock registered by `app.Exec`. Programs without it, such as the CLI and guestinit, create `clock.NewSystemClock()` or `random.NewCryptoRandom()` once in their entry point and pass it down. `just lint` enforces this.

### Errors

A switch that maps one representation to another lists every case and returns an error in `default`, never a fallback value. Where a fallback is unavoidable, it is the least permissive value.

`Close` errors:

- Written resources (files, uploads, transactions): return the error. A failed close can mean the data was not written.
- Read-only resources and connections: log at debug level with `logging.CloseAndLog` and continue.

Parse UUIDs from requests with `uuid.Parse` and handle the error. `uuid.MustParse` is only for values beanstack wrote itself, such as database rows.

### API

The API is defined in `api_proto/`. After changing a `.proto` file, run `just proto::generate` and commit the generated code in `api/`. `just ci` fails if `api/` is out of date.

Request shape is checked in a `Validate()` method in a hand-written `<message>_validate.go` next to the generated code. It builds a `violations.List` of field paths and descriptions; the CLI prints both, so the description must tell the user what to fix. Stateful checks, such as name uniqueness, stay in the handler.

Enum values are named `<ENUM>_<VALUE>`, e.g. `POOL_SCOPE_NODE_LOCAL`, with `<ENUM>_UNSPECIFIED` as the zero value, so an omitted field is distinguishable from a set one. `Validate()` refuses an unspecified value with `must be specified` and an undefined number with `must be a known <thing>`. Messages spell enum values the way clients send them.

Connect servers reject JSON requests with unknown fields as `invalid_argument`, naming the field (`strictJSONCodec`, registered in the shared handler options in `internal/shared/interceptors`). Binary protobuf requests are unaffected.

`Aborted` means nothing was changed and the call can be repeated. Clients retry it in their dial options. Never return `Aborted` after a side effect.

### Database

The control plane uses rqlite, the agent SQLite. Both use the repository pattern. In the control plane, `models/<entity>.go` declares the entity, its types and its errors, `repositories/<entity>.go` its filter and repository interface, and `repositories/<backend>/<entity>.go` implements the interface. In the agent, `repositories/<entity>.go` declares the entity and its interface. `SetX` only records a change; call the repository's `Update` before `SaveChanges`, or nothing is written.

There is no deployment to stay compatible with: edit migrations in place instead of adding new ones. Columns have no SQL `DEFAULT`; the code sets every column.

Both databases use optimistic concurrency. In the control plane, each table has a `<table>_version_check` trigger that rejects an update unless `version` increases by exactly one. Filter `UPDATE` statements by `id` only, never by `version`, or the conflicting row is filtered out before the trigger sees it. A trigger that writes a versioned row increments its `version` itself. The agent runs each update in a transaction and treats zero affected rows as a conflict.

In the control plane, every foreign key and unique constraint is named so its violation maps to a domain error: add a line to the table's `<table>_references_insert` and `<table>_references_update` triggers, or name the unique `uq_<table>_<columns>`, and add a case to `internal/controlplane/db/rqlite/constraints.go`. The tests in `constraints_test.go` fail until both exist.

### Commits

Commit messages are a single line, `type(scope): description`, lowercase, no trailing period. The scope is the package, e.g. `feat(networkmanager): metadata and dns over ipv6`; multiple packages are comma-separated: `feat(api, agent): …`.

## Tests

Four test layers, each with a separate purpose.

### Unit tests

Test one function or type in isolation, with `testing` and [testify](https://github.com/stretchr/testify). Every test and subtest calls `t.Parallel()`. Phases are marked `// arrange`, `// act`, `// assert`. Test names are sentences stating the behaviour, e.g. `TestCreateVolumeRefusesADifferentSize`. Table-driven cases are a map keyed by case description.

```sh
just test
```

Runs with the [race detector](https://go.dev/doc/articles/race_detector). `go test ./...` runs the same tests.

### Integration tests

Test a unit with its real or faked dependencies, such as a database, a temporary directory or a fake agent client, without root or a cluster. Handlers are called directly, not over the network. Written as [Ginkgo](https://onsi.github.io/ginkgo/) specs with [Gomega](https://onsi.github.io/gomega/) assertions, in files starting with `//go:build integration`.

```sh
just test-integration
```

Also runs the unit tests.

### API tests

[Hurl](https://hurl.dev) requests against a running service. They assert the API contract: status codes, error codes, error messages, field violations, response fields and enum spellings. Business logic is tested in Go. The services use [ConnectRPC](https://connectrpc.com): a call is a `POST` to `/<package>.<Service>/<Method>` with a JSON body, and an error is `{"code": …, "message": …, "details": […]}` with the matching HTTP status. Each service keeps its API tests in `api-tests/` in its package directory, e.g. `internal/controlplane/api-tests/`. Each request is preceded by a `#` comment that names the test as a lowercase sentence stating the behaviour, e.g. `# creating a pool with a taken name answers already exists`.

```sh
just test-api
```

For the control plane, `dev/run-controlplane-api-tests.sh` builds the binary with `-cover`, starts it in single-node mode with its own rqlite and NATS on separate ports and a temporary data directory, runs the Hurl files against the northbound API (passed as the `northbound` variable), stops the control plane and writes `coverage/api-controlplane.out`. CI runs it in the `api` job. List calls are server streams and are not covered yet.

For the agent, `dev/run-agent-api-tests.sh` builds the binary with `-cover`, starts it in development mode with a temporary SQLite database and a generated certificate, runs the Hurl files against the management API, stops the agent and writes `coverage/api-agent.out`. Development mode with `noPeerVerification` is what lets Hurl call it without a client certificate. Hurl gets the address as the `management` variable and calls it over TLS with `--insecure`. The managers on the node (qemu, microvm, container, volume and so on) don't run, so every call that needs one answers `unavailable`. The agent answers its own errors, such as an unknown id, as `unknown` with status 500. The tests pin both answers as they are. The agent's unix socket APIs and the `Events` stream are not covered.

For the storage manager, `dev/run-storagemanager-api-tests.sh` builds the binary with `-cover`, starts it and a volume service with a temporary volume directory, both on TCP ports, runs `volume.hurl`, stops the volume service, runs `volume-service-down.hurl` and writes `coverage/api-storagemanager.out`. Hurl gets the addresses as the `storagemanager` and `volumeservice` variables.

For the volume service, `dev/run-volumeservice-api-tests.sh` builds the binary with `-cover`, starts it with a temporary volume directory on a TCP port, runs the Hurl files, stops it and writes `coverage/api-volumeservice.out`. Hurl gets the address as the `volumeservice` variable.

Serving and transport code (listeners, interceptors, the HTTP server) has no tests of its own; the API and end-to-end tests cover it.

### End-to-end tests

[Bats](https://bats-core.readthedocs.io/) tests that run the `beanstack` CLI against the development cluster and assert on its output. With the cluster running:

```sh
just test-e2e
```

Tests are in `test/e2e/`. Each test creates its own network and instance; only fixture images are shared. Tests that need Ceph are tagged `# bats test_tags=ceph`; `just test-e2e` excludes them and `just e2e::ceph` runs only them.

`just test-e2e` imports the fixture images, runs the tests tagged `parallel` four at a time (`just e2e::test 2` for two), then the rest sequentially. Tag a test `parallel` (`# bats test_tags=parallel`, or `# bats file_tags=parallel` for a whole file) only if it runs at most one instance with 1 CPU and 512M memory, and does not read or modify node-wide state such as all host devices or all agent connections. Each instance reserves its CPUs, so four such tests fit on a 4-CPU node (a GitHub runner); more instances fail with `no node with sufficient capacity`.

CI runs them in the `e2e` job: it installs QEMU, crun and cloud-hypervisor on the runner and runs the four dev recipes with `just dev::build cover`.

Tests read cluster state through `inspect -o json` and `jq`, not the database. For agent state the CLI does not expose, `beanstack cluster node sql <node-id>` queries the node's agent database.

The Terraform provider's acceptance tests are also end-to-end tests, run with OpenTofu against the development cluster:

```sh
just terraform::test-acc
```

CI runs them in the `e2e` job, after the Bats tests.

### Coverage

`just test` and `just test-integration` write `coverage/unit.out` and `coverage/integration.out`. Coverage counts every beanstack package a test executes, not only the test's own package. To view it:

```sh
go tool cover -html=coverage/unit.out
```

With binaries built by `just dev::build cover`, the services write coverage to `/var/lib/beanstack/coverage` on stop, and the CLI writes it there during the tests. To convert it after the tests:

```sh
just dev::stop
just e2e::coverage
```

This writes `coverage/e2e.out`. `just dev::down` deletes it with the node state. The terminal server and container DHCP clients are started by beanstack and don't record coverage.

CI uploads each coverage file to [Codecov](https://codecov.io/gh/beanstack-dev/beanstack) with its own flag: `unit`, `integration`, `api`, `e2e`. Flags are carryforward: until a commit's upload for a flag arrives, or if its job fails, Codecov uses the parent commit's report for that flag, so the total doesn't drop while slower jobs run. Coverage is reported on pull requests and never fails CI. Generated code (`.pb.go`, `.connect.go`, `_bpfel.go`) is excluded.

### Mutation testing

Coverage shows which lines run, not whether the tests detect a fault in them. Mutation testing checks that:

```sh
just mutate
```

[gremlins](https://gremlins.dev) mutates the lines changed since the merge base with `origin/main` (e.g. `>` to `>=`) and runs the tests per mutation. `LIVED` is a mutation no test caught; `NOT COVERED` is a line no test in its package executes. To compare against another revision: `just mutate HEAD~3`.

On pull requests, CI runs `just mutate` against the target branch and writes the result to the run summary under "Changes no test catches". It does not fail CI.

gremlins runs on a clean checkout of `HEAD`, so uncommitted changes are not mutated. `.gremlins.yaml` configures the mutators and excluded files.

### Fuzzing

Code that parses external input, such as image layers from a registry or packets from a guest, gets fuzz tests. Currently: image layer extraction and the DHCP and DHCPv6 responders. They are native Go fuzz tests named after the property they check, not just "doesn't panic", e.g. `FuzzUntarNeverTouchesAnythingOutsideTheDestination`. `just test` runs only their seed corpus. To fuzz locally:

```sh
go test -run '^$' -fuzz=FuzzUntarNeverTouchesAnythingOutsideTheDestination ./oci/archive
```

Failing inputs are saved under `testdata/fuzz/` in the package; commit them with the fix so they stay in the seed corpus.

Fuzz tests go in the package's own test files (not a `_test` package), without a `//go:build` line, and without `t.Parallel()` or arrange/act/assert markers.

## Other checks

All included in `just ci`:

- `just vet`: builds and runs `go vet`.
- `just workflows`: actionlint on `.github/workflows/`. Also run by `just lint`.
- `just secrets`: gitleaks over the full history.
- `just reuse`: checks license information for every file against `REUSE.toml`. Don't add license or copyright headers.
- `just licenses`: checks every dependency in the binaries against `.grant.yaml`. License files syft cannot identify are reviewed by hand and listed in `.licenses-reviewed`.
- `just go-version`: checks that the Dockerfile and the Nix shell use the same Go release.
- `just proto::check-generated`: checks that `api/` matches the `.proto` files.
- `just vuln`: govulncheck on beanstack, the Terraform provider and the Go tools.
- `just terraform::vet`, `just terraform::lint`: `go vet` and golangci-lint on the Terraform provider, a separate Go module.

`just fmt` formats the code in place; it is not part of `just ci`.
