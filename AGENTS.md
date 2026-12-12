# AGENTS.md

This file is for AI coding tools that work on beanstack. `CLAUDE.md` is a symlink to it.

## What beanstack is

beanstack is a virtualization platform for virtual machines, microVMs and containers, with their networks and volumes. It's in early development. Nothing is kept compatible with older versions yet: a migration is changed in place, and an API changes when it needs to.

The bar is that of a public cloud: structured errors, a clear line between the caller's mistakes and the platform's, and proper observability. When a choice is between simple and structured, lean structured.

## How the code is built

Every layer does the same thing the same way. Adding a field touches many files, but none of them is risky, because each one follows the same pattern as its neighbours. Don't simplify by collapsing a layer or by special-casing one entity: the bugs in beanstack came from ad-hoc decisions and patterns that deviated, not from the plumbing.

Decide the right contract once and build it properly. Leaving something out is fine, but name it as a decision with a reason, not as something for later.

[documentation/development.md](documentation/development.md) has the code rules: imports, comments, time and randomness, errors, the API, the database, commit messages and the four kinds of tests. Follow it. The rules that matter most:

- The code has no comments. The exceptions are `// arrange`, `// act` and `// assert` in unit tests, and `//nolint:<linter> // <reason>` for a finding that is correct by design.
- A switch that maps one representation to another lists every case and returns an error in `default`. It never falls back to a value.
- Write explicit control flow. No inline `if err := f(); err != nil`, and no function that fills in a value through a parameter.

## Measure, don't reason

Much of beanstack talks to the kernel: eBPF, network namespaces, macvtap, systemd. Theories about it from first principles have been wrong as often as right. Before you change code to fix a theory, measure: `bpftool prog show` (with `kernel.bpf_stats_enabled=1`) tells whether a program runs, interface counters tell whether a packet arrived, `ip -o link show` settles most of the rest.

## Checking your work

If a change adds or changes behaviour, add tests for it, as CONTRIBUTING.md asks.

`just ci` runs every check that CI runs. Run it before you call a change done. If `just` isn't on your PATH, run `nix develop --command just ci`. If that fails too, ask instead of installing tools.

The dev shell installs a pre-commit hook that runs lint and the tests. If it refuses a commit, fix the cause and commit again. Never skip it with `--no-verify`.

Don't run the development cluster's recipes (`just dev::build`, `just dev::down`, `just dev::install`, `just dev::start`). They use `sudo`, stop the node and delete its state. The person you work with runs them, always all four and in this order. Your own verification stops at the build, `go vet` and the tests. Say what needs a run on the development cluster, and wait.

Many things in beanstack only fail on a real node. Write down what you didn't verify, in the pull request description. A change that quietly suggests it was tested is worse than one more line.

## Commits and pull requests

[CONTRIBUTING.md](CONTRIBUTING.md) explains how changes are proposed and how pull requests are titled. Follow it. In short: a commit message and a pull request title are one line, `type(scope): description`, lowercase, without a full stop, with the package as the scope.

Every change reaches `main` through a pull request. Open it as a draft, with a description that says what changed, why, and what wasn't verified, and tell the person you work with about it. Don't mark it ready for review: the maintainer checks CI, reviews the code, asks for changes and says when it's ready. A maintainer merges every pull request. Don't merge one yourself.

Don't add license or copyright headers to files. `REUSE.toml` sets the license for every file in the repository.

## Security

beanstack runs other people's workloads next to each other, so a vulnerability in it can let one tenant reach another or the host. If you find one, don't describe it in a public issue, pull request or commit message. Tell the person you're working with and point them to [SECURITY.md](SECURITY.md), which explains how to report it privately.
