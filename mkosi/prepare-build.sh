#!/usr/bin/env bash

set -eux

# only run in build image
[[ "$1" != "build" ]] && exit 0

tempdir="$(mktemp -d)"

curl -L "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" -o "$tempdir/golang.tar.gz"
tar -C "$BUILDROOT/usr/local" -xzf "$tempdir/golang.tar.gz"

rm -rf "$tempdir"

mkosi-chroot sh -c "cd $CHROOT_SRCDIR && /usr/local/go/bin/go mod download"
