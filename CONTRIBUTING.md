# Contributing to beanstack

## Before you start

Bug fixes and small changes: open a pull request. Larger changes and new features: open an issue first to agree on the approach.

beanstack is in early development. APIs, the database schema and the configuration change without notice; there is no backwards compatibility yet.

Vulnerabilities are not reported in issues or pull requests; see [SECURITY.md](SECURITY.md).

## Making a change

1. Fork the repository and create a branch.
2. Make the change. Changed or new behaviour needs tests.
3. Run `just ci`: linters, tests and all other CI checks.
4. Open a pull request against `main`.

Tooling, the local cluster, code rules and test layers are described in [documentation/development.md](documentation/development.md).

`just ci` does not run the end-to-end tests, which need a running node. The eBPF datapath, guests and instance networking can only be verified on a node. For changes there, run the covering end-to-end tests against a development cluster and list them in the pull request. State what was not run. Untested changes are acceptable if the pull request says so.

## Commits and pull request titles

Pull requests are rebase-merged, so every commit lands on `main` unchanged. Commit messages and pull request titles use this format:

```
type(scope): description
```

Lowercase, no trailing period. The scope is the package, e.g. `fix(networkmanager): keep the gateway neighbours on reconfigure`; multiple packages are comma-separated: `feat(api, agent): …`.

Types:

- `feat`: new feature
- `fix`: bug fix
- `refactor`: code change without behaviour change
- `perf`: performance improvement
- `test`: tests only
- `docs`: documentation only
- `style`: formatting only
- `build`: build, dev shell or dependencies
- `ci`: GitHub workflows
- `chore`: other, e.g. routine dependency updates
- `revert`: reverts an earlier commit

`!` after the scope marks a breaking change: `feat(api)!: …`. A CI check rejects pull request titles that don't match.

Commit messages are a single line with no body. Rationale and unverified parts go in the pull request description. The changelog is built from pull request titles.

Before merge, squash fixup commits into the commit they fix. Update the branch by rebasing onto `main`, not by merging `main` into it; `main` requires linear history.

## License

Contributions are licensed under the [GNU Affero General Public License v3.0 or later](LICENSE). Contributions to the eBPF programs in `internal/networkmanager/bpf` are licensed under [MIT](LICENSES/MIT.txt) or [GPL-2.0](LICENSES/GPL-2.0-only.txt), like the programs.

Don't add license or copyright headers. `REUSE.toml` declares the license of every file; `just reuse` checks it.

Dependencies linked into the binaries must be under an AGPL-compatible license:

- AGPL-3.0
- Apache-2.0
- BSD-2-Clause
- BSD-3-Clause
- ISC
- MIT
- MPL-2.0

For multi-licensed dependencies, every license must be on the list. `just licenses` (part of `just ci`) fails on any other license or a missing one. License files syft cannot identify are reviewed by hand and added to `.licenses-reviewed`. Adding a license to the list requires an issue first.
