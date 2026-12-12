# Contributing to beanstack

Thanks for your interest in contributing. This guide explains how to propose a change and what a pull request needs.

## Before you start

For bug fixes and small changes, open a pull request directly. For larger changes or new features, open an issue first and describe what you want to do, so we can agree on the approach before you spend time on it.

beanstack is in early development. Interfaces, the database schema and the configuration change without notice, and nothing is kept compatible with older versions yet.

To report a vulnerability, don't open an issue or a pull request. Follow [SECURITY.md](SECURITY.md) instead.

## Making a change

1. Fork the repository and create a branch for your change.
2. Make your change. If it adds or changes behaviour, add tests for it.
3. Run `just ci`. It runs the linters, the tests and every other check that CI runs.
4. Open a pull request against `main`.

The [development docs](documentation/development.md) explain how to set up the tools, how to run beanstack on your machine, which rules the code follows and which kind of test a change needs.

`just ci` needs no running cluster, so it doesn't run the end-to-end tests. Much of beanstack only shows whether it works on a real node: the eBPF datapath, the guests, networking between instances. If your change touches those, run the end-to-end tests that cover it against your development cluster, and say in the pull request which ones you ran. If you couldn't run something, say that too. A change that was not tried on a node is fine, as long as the pull request doesn't suggest it was.

## Commits and pull request titles

Pull requests are rebased onto `main`, so every commit of your branch lands on `main` as it is. Every commit message follows this format, and so does the pull request title:

```
type(scope): description
```

It's lowercase and has no full stop. The scope is the package the change is in, like `fix(networkmanager): keep the gateway neighbours on reconfigure`. A change that spans packages lists them: `feat(api, agent): …`.

The type is one of these:

- `feat`: a new feature
- `fix`: a bug fix
- `refactor`: a change to the code that changes no behaviour
- `perf`: a change that makes something faster
- `test`: tests only
- `docs`: documentation only
- `style`: formatting only
- `build`: the build, the dev shell or dependencies
- `ci`: the GitHub workflows
- `chore`: anything else, like routine dependency updates
- `revert`: reverts an earlier commit

A `!` after the scope marks a breaking change: `feat(api)!: …`. A check on every pull request refuses a title that doesn't follow this format.

A commit message is one line without a body. If something about your change is worth keeping, like why it has its shape or what you didn't verify, write it in the pull request description. The pull request title matters on its own too: the changelog will be made from the titles.

Before your pull request is merged, clean up its commits. A commit that fixes an earlier commit on the branch belongs in that commit, so squash it in. Keep the branch up to date by rebasing it onto `main`, not by merging `main` into it: `main` only takes a linear history.

## License

By contributing, you agree that your contributions are licensed under the [GNU Affero General Public License v3.0 or later](LICENSE). Changes to the eBPF programs in `internal/networkmanager/bpf` are licensed under [MIT](LICENSES/MIT.txt) or [GPL-2.0](LICENSES/GPL-2.0-only.txt), like the programs themselves.

Don't add license or copyright headers to files. `REUSE.toml` declares the license of every file, and `just reuse` checks it.

beanstack's binaries may only use dependencies under licenses that are compatible with the AGPL:

- AGPL-3.0
- Apache-2.0
- BSD-2-Clause
- BSD-3-Clause
- ISC
- MIT
- MPL-2.0

If a dependency has more than one license, each of them must be on this list. `just ci` checks this with `just licenses`. It fails when a dependency has a license that isn't on the list, or no license at all. If syft can't identify a license file, read it and add it to `.licenses-reviewed`. A dependency with a new license is a decision, not an edit to the list: open an issue first.
