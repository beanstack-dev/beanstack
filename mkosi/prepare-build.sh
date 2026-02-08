#!/usr/bin/env bash

set -eu

# only run in build image
[[ "$1" != "build" ]] && exit 0

GO_VERSION=1.25.7

mkdir -p "$BUILDROOT/usr/local/share/ca-certificates/"
curl -o "$BUILDROOT/usr/local/share/ca-certificates/RaccoonCloud.pem" https://step-ca.internal.raccoon-cloud.home.arpa/roots.pem
mkosi-chroot update-ca-certificates

tempdir="$(mktemp -d)"

curl -L "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" -o "$tempdir/golang.tar.gz"
tar -C "$BUILDROOT/usr/local" -xzf "$tempdir/golang.tar.gz"

rm -rf "$tempdir"

mkosi-chroot sh -c "cd $CHROOT_SRCDIR && /usr/local/go/bin/go mod download"
