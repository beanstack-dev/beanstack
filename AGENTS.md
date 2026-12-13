# AGENTS.md

Instructions for AI coding tools working on beanstack. `CLAUDE.md` is a symlink to this file.

## Project

beanstack is a virtualization platform for virtual machines, microVMs and containers, with their networks and volumes. Early development: migrations are edited in place and APIs change as needed, with no backwards compatibility.

The quality bar is a public cloud's: structured errors, a clear distinction between caller errors and platform errors, and proper observability. Between simple and structured, choose structured.

## Code structure

Every layer implements the same thing the same way. Adding a field touches many files, but each change follows the pattern of its neighbours and carries little risk. Don't collapse layers or special-case one entity: beanstack's bugs came from ad-hoc decisions and deviating patterns, not from the plumbing.

Decide a contract once and implement it fully. Leaving something out is acceptable when it is stated as a decision with a reason, not deferred.

[documentation/development.md](documentation/development.md) defines the code rules (imports, comments, time and randomness, errors, API, database, commit messages) and the test layers. The most important:

- No comments in code, except `// arrange`, `// act`, `// assert` in unit tests, one `#` comment naming each request in a Hurl file, and `//nolint:<linter> // <reason>` for a finding that is correct by design.
- A switch mapping one representation to another lists every case and returns an error in `default`, never a fallback value.
- Explicit control flow: no inline `if err := f(); err != nil`, no functions that fill in a value through a parameter.

## Measure, don't reason

Much of beanstack interacts with the kernel: eBPF, network namespaces, macvtap, systemd. First-principles theories about it have been wrong as often as right. Measure before changing code: `bpftool prog show` (with `kernel.bpf_stats_enabled=1`) shows whether a program runs, interface counters show whether packets arrive, `ip -o link show` answers most of the rest.

## Verification

Changed or new behaviour needs tests (see CONTRIBUTING.md).

`just ci` runs all CI checks except the API and end-to-end tests. Run it before considering a change done. If `just` is not on `PATH`, use `nix develop --command just ci`; if that fails, ask instead of installing tools.

The dev shell installs a pre-commit hook running lint and the tests. If it rejects a commit, fix the cause. Never use `--no-verify`.

Don't run the development cluster recipes (`just dev::build`, `just dev::down`, `just dev::install`, `just dev::start`): they use `sudo`, stop the node and delete its state. The maintainer runs them, always all four, in that order. Verification ends at the build, `go vet` and the tests; state what needs a run on the development cluster and wait.

Many failures only occur on a real node. List what was not verified in the pull request description. A change that implies it was tested when it wasn't is worse than one more line.

## Commits and pull requests

[CONTRIBUTING.md](CONTRIBUTING.md) defines how changes are proposed and how pull requests are titled. Commit messages and pull request titles are one line, `type(scope): description`, lowercase, no trailing period, with the package as the scope.

Every change reaches `main` through a pull request. Open it as a draft, with a description of what changed, why, and what was not verified, and tell the maintainer. Don't mark it ready for review: the maintainer checks CI, reviews, requests changes and decides when it is ready. Only the maintainer merges.

Don't add license or copyright headers. `REUSE.toml` sets the license for every file.

## Security

beanstack runs different tenants' workloads side by side; a vulnerability can let one tenant reach another or the host. Don't describe a vulnerability you find in a public issue, pull request or commit message. Tell the person you work with and refer them to [SECURITY.md](SECURITY.md).
