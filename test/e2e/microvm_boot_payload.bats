# bats file_tags=parallel

load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/fixtures'

IMAGE_MODE_ROOTFS_NAME="it-fixture-image-mode-rootfs"

ensure_image_mode_rootfs() {
  local found
  found=$(beanstack image list -o json | jq -r --arg name "$IMAGE_MODE_ROOTFS_NAME" '[.images[]? | select(.name == $name)] | length')

  if [[ "$found" -eq 0 ]]; then
    truncate -s 8M "$BATS_FILE_TMPDIR/image-mode.ext4"
    mkfs.ext4 -q "$BATS_FILE_TMPDIR/image-mode.ext4"
    beanstack image import rootfs "$BATS_FILE_TMPDIR/image-mode.ext4" --name "$IMAGE_MODE_ROOTFS_NAME" --quiet -o json >&2
  fi

  printf '%s' "$IMAGE_MODE_ROOTFS_NAME"
}

setup_file() {
  ensure_fixture_kernel > "$BATS_FILE_TMPDIR/fixture_kernel"
  ensure_fixture_rootfs > "$BATS_FILE_TMPDIR/fixture_rootfs"
  ensure_image_mode_rootfs > "$BATS_FILE_TMPDIR/image_mode_rootfs"
}

setup() {
  FIXTURE_KERNEL=$(cat "$BATS_FILE_TMPDIR/fixture_kernel")
  FIXTURE_ROOTFS=$(cat "$BATS_FILE_TMPDIR/fixture_rootfs")
  IMAGE_MODE_ROOTFS=$(cat "$BATS_FILE_TMPDIR/image_mode_rootfs")

  TEST_NETWORK_NAME=$(unique_name "it-payload")
  run beanstack network create --name "$TEST_NETWORK_NAME" --transport vlan --vlan-id "$(unique_vlan_id)" -o json
  assert_success
  TEST_NETWORK_ID=$(echo "$output" | jq -r '.id')

  TEST_INSTANCE_ID=""
}

teardown() {
  if [[ -n "$TEST_INSTANCE_ID" ]]; then
    beanstack instance delete "$TEST_INSTANCE_ID" --force >/dev/null 2>&1 || true
  fi
  beanstack network delete "$TEST_NETWORK_ID" >/dev/null 2>&1 || true
}

wait_for_payload() {
  local id="$1" waited=0 payload

  while true; do
    payload=$(curl -s --unix-socket "/run/beanstack/microvms/${id}/api.sock" \
      http://localhost/api/v1/vm.info 2>/dev/null | jq -c '.config.payload // empty' 2>/dev/null)

    if [[ -n "$payload" ]]; then
      echo "$payload"
      return 0
    fi

    sleep 1
    waited=$((waited + 1))
    if [[ $waited -ge 60 ]]; then
      return 1
    fi
  done
}

start_and_read_payload() {
  local rootfs="$1"

  run create_instance_from_spec "$(microvm_spec_yaml "$(unique_name it-payload)" \
    "$rootfs" "$FIXTURE_KERNEL" "$TEST_NETWORK_ID")" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  run wait_for_payload "$TEST_INSTANCE_ID"
  assert_success
  PAYLOAD="$output"
}

@test "a beanstack init mode rootfs boots with the initramfs and no root= on the cmdline" {
  start_and_read_payload "$FIXTURE_ROOTFS"

  run jq -r '.initramfs' <<< "$PAYLOAD"
  refute_output "null"

  run jq -r '.cmdline' <<< "$PAYLOAD"
  assert_output --partial "console=ttyS0"
  refute_output --partial "root="
}

@test "an image init mode rootfs boots with root=/dev/vda and no initramfs" {
  start_and_read_payload "$IMAGE_MODE_ROOTFS"

  run jq -r '.initramfs' <<< "$PAYLOAD"
  assert_output "null"

  run jq -r '.cmdline' <<< "$PAYLOAD"
  assert_output --partial "root=/dev/vda"
}
