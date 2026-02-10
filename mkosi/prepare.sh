#!/usr/bin/env bash

set -eu

# only run in build image
[[ "$1" != "final" ]] && exit 0

FIRECRACKER_VERSION=1.14.1

tempdir="$(mktemp -d)"

curl -L "https://github.com/firecracker-microvm/firecracker/releases/download/v${FIRECRACKER_VERSION}/firecracker-v${FIRECRACKER_VERSION}-x86_64.tgz" -o "$tempdir/firecracker.tar.gz"
tar -C "$tempdir/extracted" -xzf "$tempdir/firecracker.tar.gz"

cp "$tempdir/extracted/release-v${FIRECRACKER_VERSION}-x86_64/firecracker-v${FIRECRACKER_VERSION}-x86_64" "$BUILDROOT/usr/bin/firecracker"
cp "$tempdir/extracted/release-v${FIRECRACKER_VERSION}-x86_64/jailer-v${FIRECRACKER_VERSION}-x86_64" "$BUILDROOT/usr/bin/jailer"

rm -rf "$tempdir"
