# Development

This page is for people who work on beanstack. It explains how to run beanstack from your working copy, which rules the code follows and how to test a change.

## Set up

The [README](../README.md#development) lists the tools you need and how to get them with Nix. Once you have them, run `just` in the repository to see the recipes.

Before you push, run `just ci`. The GitHub workflow in `.github/workflows/ci.yaml` runs exactly `just ci` in the Nix shell, and runs the API tests and the end-to-end tests in jobs of their own. On a pull request, CI also runs mutation testing and lists the result in the run's summary. Fuzzing is run by hand. Both are described under [Tests](#tests). `just ci` needs no running cluster and leaves both of those out.

The Nix shell installs a pre-commit hook. It runs `just test`, `just lint`, `just terraform::lint`, `just arch` and `reuse lint`, and checks the staged changes for secrets with gitleaks. If it refuses a commit, fix the cause and commit again. Don't skip it with `--no-verify`.

## Run beanstack locally

beanstack runs as systemd units on the development machine, so the machine is the cluster's only node. Run these four recipes, always all four and in this order:

```sh
just dev::build
just dev::down
just dev::install
just dev::start
```

- `dev::build` builds every binary and the guest initramfs into `build/` with Podman.
- `dev::down` stops the node and deletes its state: the agent's database, `node.yaml`, instances, images and volumes.
- `dev::install` installs `build/`, the systemd units from `systemd/` and the configs from `cmd/*/config.yaml` into `/usr/local` and `/etc/beanstack`.
- `dev::start` starts rqlite, NATS and Grafana with Podman Compose, starts the units and joins the node to its control plane.

These recipes run `sudo`. Don't restart a single service instead: a restart keeps the old agent database, and its schema may no longer match the code.

`compose.yaml` defines the services the control plane needs. Grafana runs on port 3000 and receives the traces and metrics of beanstack's services over OpenTelemetry. To keep the node's state but stop its services, run `just dev::stop`.

The development machine runs SELinux in permissive mode, because microVMs can't start under enforcing yet. If a service fails with a permission error you can't explain, suspect SELinux first.

## Code rules

`just lint` and `just arch` check most of the rules below, so `just ci` and the pre-commit hook fail when a change breaks one. `.golangci.yml` configures the linters.

### Imports

`arch-go.yml` says which packages may import which. A component in `internal/<component>` imports only its own packages, `api/`, `internal/shared/` and `internal/utils/`. `api/` imports nothing from the services, and no package under `cmd/` imports another. Every package needs a rule in `arch-go.yml`, so when you add a top-level directory or a component, add its rule in the same commit.

If a component needs a type from another component, the type belongs in `internal/shared/`, or the component declares its own. Note that arch-go reads packages like `go build` does, so it doesn't check imports in test files or in files behind a build tag.

### Comments

The code has no comments. If a decision needs explaining, explain it in the documentation instead. There are two exceptions:

- `// arrange`, `// act` and `// assert` in unit tests.
- `//nolint:<linter> // <reason>` on the line that a linter flags, for a finding that is correct by design. It names exactly one linter and gives a reason in one clause. A real finding gets fixed instead.

### Time and randomness

Outside tests, don't call `crypto/rand`, `time.Now`, `time.Since` or `time.Until` directly. Take a `clock.Service` from [go-clock](https://github.com/The127/go-clock) or a `random.Service` from [go-random](https://github.com/The127/go-random) as a dependency. A service that uses dependency injection takes the clock that `app.Exec` registers. A program without it, like the CLI or guestinit, creates `clock.NewSystemClock()` or `random.NewCryptoRandom()` once in its entry point and passes it down. `just lint` fails on a call that breaks these rules.

### Errors

A switch that maps one representation to another lists every case and returns an error in `default`. It never falls back to a value. If a fallback can't be avoided, it falls back to the value that allows the least.

When you close something, the error handling depends on what you closed:

- If you wrote to it, like a file, an upload or a transaction, return the error from `Close`. A failed close can mean that the data never arrived.
- If you only read from it, or it's a connection, log the error at debug level with `logging.CloseAndLog` and carry on.

Parse a UUID from a request with `uuid.Parse` and handle the error. Use `uuid.MustParse` only for values that beanstack wrote itself, like a row from its database.

### API

The API is defined in `.proto` files in `api_proto/`. After you change one, run `just proto::generate` and commit the Go code it writes to `api/`. `just ci` fails if `api/` doesn't match the `.proto` files.

Check the shape of a request in a `Validate()` method in a hand-written `<message>_validate.go` file next to the generated code. It builds a `violations.List` with the path of each bad field and a description. The CLI prints both to the user, so write the description for someone who fixes their spec. Checks that need state, like whether a name is taken, stay in the handler.

An enum's values are named `<ENUM>_<VALUE>`, like `POOL_SCOPE_NODE_LOCAL`, and its zero value is `<ENUM>_UNSPECIFIED`, so a field the client left out can be told apart from a real value. `Validate()` refuses an unspecified value with `must be specified` and a number the enum doesn't have with `must be a known <thing>`. A message that names an enum value uses the same spelling a client sends.

An RPC that answers `Aborted` has changed nothing, so the call is safe to repeat. The clients retry it at the point where they dial. Don't return `Aborted` after a side effect.

### Database

The control plane stores its data in rqlite, the agent in SQLite. Both use the same repository pattern: `repositories/<entity>.go` declares the entity and its interface, and `repositories/<backend>/<entity>.go` implements it. Note that `SetX` on an entity only records the change. Call the repository's `Update` before `SaveChanges`, or nothing is written.

beanstack has no deployment to stay compatible with, so change a migration in place instead of adding a new one. Don't give a column an SQL `DEFAULT`; the code sets every column.

Both databases refuse an update to a row that someone else changed since it was read. In the control plane, each table has a `<table>_version_check` trigger that refuses an update unless it raises `version` by exactly one. Filter an `UPDATE` by `id` only, never by `version`, or the trigger never sees the conflicting row. A trigger that writes a versioned row raises its `version` itself. The agent runs each update in a transaction and treats an update that changed no row as a conflict.

In the control plane, a foreign key or a unique constraint needs a name, so that its violation becomes a domain error. Add a line to the table's `<table>_references_insert` and `<table>_references_update` triggers, or name the unique constraint `uq_<table>_<columns>`, and add a case to `internal/controlplane/db/rqlite/constraints.go`. The tests in `constraints_test.go` next to it fail until both exist.

### Commits

A commit message is one line, without a body: `type(scope): description`, in lowercase and without a full stop. The scope is the package, like `feat(networkmanager): metadata and dns over ipv6`. A change that spans packages lists them: `feat(api, agent): …`.

## Tests

beanstack has four kinds of tests. Each kind has one job.

### Unit tests

A unit test checks one function or type on its own. It uses the standard `testing` package with [testify](https://github.com/stretchr/testify), calls `t.Parallel()` in the test and in every subtest, and marks its phases with `// arrange`, `// act` and `// assert`. Its name is a sentence that says what it checks, like `TestCreateVolumeRefusesADifferentSize`. A table of cases is a map, keyed by the description of each case.

```sh
just test
```

This runs them with Go's [race detector](https://go.dev/doc/articles/race_detector). `go test ./...` runs exactly these tests too.

### Integration tests

An integration test checks a unit together with its dependencies, real or faked, like a temporary directory or a fake agent client. It runs in-process, without root and without a cluster, and calls a handler directly instead of over the network. Integration tests are [Ginkgo](https://onsi.github.io/ginkgo/) specs with [Gomega](https://onsi.github.io/gomega/) assertions, and their files start with `//go:build integration`.

```sh
just test-integration
```

This runs the unit tests too.

### API tests

API tests run [Hurl](https://hurl.dev) requests against a running service. They assert the API contract: status codes, error codes, error messages, field violations, response fields and enum spellings. Business logic is tested in Go. beanstack's services use [ConnectRPC](https://connectrpc.com): a call is a `POST` to `/<package>.<Service>/<Method>` with a JSON body, and an error is `{"code": …, "message": …, "details": […]}` with the matching HTTP status. Each service keeps its API tests in `api-tests/` in its package directory, e.g. `internal/controlplane/api-tests/`. Run them with:

```sh
just test-api
```

For the control plane, `dev/run-controlplane-api-tests.sh` builds the binary with `-cover`, starts it in single-node mode with its own rqlite and NATS on separate ports and a temporary data directory, runs the Hurl files against the northbound API (passed as the `northbound` variable), stops the control plane and writes `coverage/api-controlplane.out`. CI runs `just test-api` in the separate `api` job; `just ci` does not include it. List calls are server streams and are not covered yet.

Code that only serves or carries requests, like listeners, interceptors and the HTTP server, has no tests of its own. The API tests and the end-to-end tests cover it.

### End-to-end tests

End-to-end tests use beanstack the way an operator does. They run the `beanstack` CLI against the development cluster with [Bats](https://bats-core.readthedocs.io/) and check what it prints. Start the cluster first, then run:

```sh
just test-e2e
```

The tests are in `test/e2e/`. Each test creates its own network and instance; only the fixture images are shared. A test that needs a Ceph cluster carries the tag `# bats test_tags=ceph`. `just test-e2e` leaves those out, and `just e2e::ceph` runs only them.

`just test-e2e` imports the fixture images first, then runs the tests tagged `parallel` four at a time (`just e2e::test 2` runs two), then the others one at a time. A test is tagged `parallel` (`# bats test_tags=parallel`, or `# bats file_tags=parallel` when the whole file is) only if it runs at most one instance with 1 CPU and at most 512M of memory, and doesn't look at or change anything the whole node shares, like every device on the host or every connection to the agent. Every instance reserves its CPUs on the node, so four such tests fit on a node with four CPUs, the size of a GitHub runner; a test that runs more would see `no node with sufficient capacity` next to the others. A test without the tag always works, just slower.

CI runs them too, in the `e2e` job of `.github/workflows/ci.yaml`: it installs QEMU, crun and cloud-hypervisor on the runner and runs the same four recipes as you do, with `just dev::build cover`.

To read the state of the cluster in a test, use the CLI's `inspect -o json` and `jq`, not the database. For state that the CLI doesn't show, `beanstack cluster node sql <node-id>` queries a node's agent database.

The Terraform provider's acceptance tests are end-to-end tests too. They run OpenTofu against the development cluster:

```sh
just terraform::test-acc
```

### Coverage

`just test` and `just test-integration` measure coverage and write it to `coverage/unit.out` and `coverage/integration.out`. The coverage counts every package of beanstack that a test runs, not only the package it's in. To see which lines a set of tests runs, open its file:

```sh
go tool cover -html=coverage/unit.out
```

The end-to-end tests measure coverage too, if the binaries were built with `just dev::build cover`. The services write it to `/var/lib/beanstack/coverage` when they stop, and the CLI writes it there during the tests. After the tests, stop the services and convert it:

```sh
just dev::stop
just e2e::coverage
```

This writes `coverage/e2e.out`. `just dev::down` deletes the measured coverage with the rest of the node's state. The terminal server and the DHCP client of containers are started by beanstack itself and don't measure coverage.

CI uploads the coverage files to [Codecov](https://codecov.io/gh/beanstack-dev/beanstack), each with its own flag: `unit`, `integration`, `api` and `e2e`. The flags are carryforward: until a commit's upload for a flag arrives, or when its job fails, Codecov uses that flag's report from the parent commit, so the total does not drop while the slower jobs run. Codecov shows the coverage on each pull request, and low coverage doesn't fail CI. It leaves out generated code: the `.pb.go`, `.connect.go` and `_bpfel.go` files.

### Mutation testing

Coverage shows which lines the tests run, not whether they'd notice a mistake in them. To check that, run:

```sh
just mutate
```

[gremlins](https://gremlins.dev) makes small changes to the lines your commits changed since they split off from `origin/main`, like `>` to `>=`, and runs the tests after each change. `LIVED` marks a change that no test caught, and `NOT COVERED` a line that no test of its package runs. To compare with another branch or commit, name it, like `just mutate HEAD~3`.

On a pull request, CI runs `just mutate` against the target branch and lists the result under "Changes no test catches" in the run's summary. It doesn't fail CI.

gremlins runs in a clean copy of your last commit, so it doesn't see uncommitted changes. `.gremlins.yaml` sets which kinds of changes it makes and which files it leaves out, like generated code.

### Fuzzing

Code that reads input from outside beanstack, like an image layer from a registry or a packet from a guest, should have fuzz tests; today the image layer extraction and the DHCP and DHCPv6 responders have them. They are native Go fuzz tests, like `func FuzzUntarNeverTouchesAnythingOutsideTheDestination(f *testing.F)`, and their name is a sentence that says the property they check, not only that nothing panics. `just test` runs only their seed inputs. To fuzz one locally, run:

```sh
go test -run '^$' -fuzz=FuzzUntarNeverTouchesAnythingOutsideTheDestination ./oci/archive
```

When it finds an input that breaks the property, Go saves it under `testdata/fuzz/` in the package. Commit it with the fix, so the test keeps running it as a seed.

Put fuzz tests in a test file of the package itself, not of a `_test` package, and without a `//go:build` line. Unlike unit tests, a fuzz test calls no `t.Parallel()` and carries no `// arrange`, `// act` and `// assert` markers.

## Other checks

`just ci` runs these too, and you can run each on its own:

- `just vet` builds the code and runs `go vet`.
- `just workflows` checks the GitHub workflows in `.github/workflows/` with actionlint. `just lint` runs it too.
- `just fmt` formats the code in place.
- `just secrets` checks every commit for secrets, like private keys.
- `just reuse` checks that every file has license information, as `REUSE.toml` says. Don't add license or copyright headers to files.
- `just licenses` checks that every dependency in beanstack's binaries uses a license that `.grant.yaml` allows. If syft can't identify a license file, read it and add it to `.licenses-reviewed`.
- `just go-version` checks that the Dockerfile builds with the same Go release as the Nix shell.
- `just proto::check-generated` checks that `api/` matches the `.proto` files.
- `just vuln` checks the dependencies of beanstack, the Terraform provider and the Go tools for known vulnerabilities with govulncheck.
