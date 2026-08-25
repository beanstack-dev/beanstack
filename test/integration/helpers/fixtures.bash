IT_FIXTURE_VM_IMAGE_NAME="it-fixture-debian-bookworm"
IT_FIXTURE_VM_IMAGE_URL="https://cloud.debian.org/images/cloud/bookworm/latest/debian-12-genericcloud-amd64.qcow2"

IT_FIXTURE_ROOTFS_NAME="it-fixture-alpine-rootfs"
IT_FIXTURE_ROOTFS_SOURCE="oci://docker.io/library/alpine:latest"

IT_FIXTURE_CONTAINER_IMAGE_NAME="it-fixture-alpine-container"
IT_FIXTURE_CONTAINER_IMAGE_SOURCE="oci://docker.io/library/alpine:latest"

FIRECRACKER_KERNEL_S3="https://s3.amazonaws.com/spec.ccfc.min"

_ensure_named_image() {
  local name="$1" type="$2" source="$3"

  local found
  found=$(beanstack image list -o json | jq -r --arg name "$name" '[.images[]? | select(.name == $name)] | length')

  if [[ "$found" -eq 0 ]]; then
    beanstack image import "$type" "$source" --name "$name" --quiet -o json >&2
  fi

  printf '%s' "$name"
}

ensure_fixture_vm_image() {
  _ensure_named_image "$IT_FIXTURE_VM_IMAGE_NAME" vm "$IT_FIXTURE_VM_IMAGE_URL"
}

ensure_fixture_rootfs() {
  _ensure_named_image "$IT_FIXTURE_ROOTFS_NAME" rootfs "$IT_FIXTURE_ROOTFS_SOURCE"
}

ensure_fixture_container_image() {
  _ensure_named_image "$IT_FIXTURE_CONTAINER_IMAGE_NAME" oci "$IT_FIXTURE_CONTAINER_IMAGE_SOURCE"
}

resolve_latest_firecracker_kernel_url() {
  local prefix
  prefix=$(curl -fsSL "${FIRECRACKER_KERNEL_S3}?list-type=2&prefix=firecracker-ci/&delimiter=/" | grep -oP '(?<=<Prefix>)firecracker-ci/[0-9]{8}-[a-f0-9]+-0/' | sort | tail -1)

  local key
  key=$(curl -fsSL "${FIRECRACKER_KERNEL_S3}?list-type=2&prefix=${prefix}x86_64/vmlinux-" | grep -oP '(?<=<Key>)[^<]+' | grep -v -- '-no-acpi' | grep -v '\.config$' | sort -V | tail -1)

  printf '%s/%s' "$FIRECRACKER_KERNEL_S3" "$key"
}

ensure_fixture_kernel() {
  local url version name
  url=$(resolve_latest_firecracker_kernel_url)
  version="${url##*vmlinux-}"
  name="it-fixture-firecracker-kernel-${version}"

  _ensure_named_image "$name" kernel "$url"
}
