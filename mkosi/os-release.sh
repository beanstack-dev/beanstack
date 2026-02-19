#!/usr/bin/env bash

set -eux

echo '' > "$BUILDROOT/usr/lib/os-release"

if [[ -n ${IMAGE_ID+x} ]]; then
  echo "ID=\"$IMAGE_ID\"" >> "$BUILDROOT/usr/lib/os-release"
fi

if [[ -n ${IMAGE_NAME+x} ]]; then
  echo "NAME=\"$IMAGE_NAME\"" >> "$BUILDROOT/usr/lib/os-release"
fi

if [[ -n ${IMAGE_VERSION+x} ]]; then
  echo "VERSION=\"$IMAGE_VERSION\"" >> "$BUILDROOT/usr/lib/os-release"
fi

if [[ -n ${IMAGE_HOME_URL+x} ]]; then
  echo "HOME_URL=\"$IMAGE_HOME_URL\"" >> "$BUILDROOT/usr/lib/os-release"
fi

if [[ -n ${PORTABLE_PREFIXES+x} ]]; then
  echo "PORTABLE_PREFIXES=\"$PORTABLE_PREFIXES\"" >> "$BUILDROOT/usr/lib/os-release"
fi

rm "$BUILDROOT/etc/os-release"
