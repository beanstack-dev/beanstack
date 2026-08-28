load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/fixtures'
load 'helpers/lifecycle'

setup_file() {
  ensure_fixture_kernel > "$BATS_FILE_TMPDIR/fixture_kernel_name"
  ensure_fixture_rootfs > "$BATS_FILE_TMPDIR/fixture_rootfs_name"
}

setup() {
  FIXTURE_KERNEL_NAME=$(cat "$BATS_FILE_TMPDIR/fixture_kernel_name")
  FIXTURE_ROOTFS_NAME=$(cat "$BATS_FILE_TMPDIR/fixture_rootfs_name")

  TEST_NETWORK_NAME=$(unique_name "it-net")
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

@test "a rootfs imported from oci records beanstack init mode" {
  local init_mode
  init_mode=$(beanstack image list -o json | jq -r --arg name "$FIXTURE_ROOTFS_NAME" '.images[] | select(.name == $name) | .initMode')

  assert_equal "$init_mode" "beanstack"
}

@test "microvm cloud-init round-trips to the instance row" {
  local name spec details
  name=$(unique_name "it-microvm")

  spec=$(microvm_spec_yaml "$name" "$FIXTURE_ROOTFS_NAME" "$FIXTURE_KERNEL_NAME" "$TEST_NETWORK_ID")
  spec="${spec}
  cloudInit:
    user: user-payload
    metadata: meta-payload
    vendor: vendor-payload
    network: network-payload"

  run create_instance_from_spec "$spec"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  details=$(beanstack cluster sql --query "select details from instances where id = '$TEST_INSTANCE_ID'" -o json | jq -r ".[0].details")

  assert_equal "$(echo "$details" | jq -r '.cloudInitUserData')" "user-payload"
  assert_equal "$(echo "$details" | jq -r '.cloudInitMetaData')" "meta-payload"
  assert_equal "$(echo "$details" | jq -r '.cloudInitVendorData')" "vendor-payload"
  assert_equal "$(echo "$details" | jq -r '.cloudInitNetworkConfig')" "network-payload"
}

@test "creating a microvm and deleting it works" {
  local name
  name=$(unique_name "it-microvm")

  assert_create_and_delete_works "$(microvm_spec_yaml "$name" "$FIXTURE_ROOTFS_NAME" "$FIXTURE_KERNEL_NAME" "$TEST_NETWORK_ID")"
}

@test "deleting a running microvm without --force fails, with --force succeeds" {
  local name
  name=$(unique_name "it-microvm")

  assert_delete_while_running_requires_force "$(microvm_spec_yaml "$name" "$FIXTURE_ROOTFS_NAME" "$FIXTURE_KERNEL_NAME" "$TEST_NETWORK_ID")"
}

@test "creating, starting, stopping, and deleting a microvm works" {
  local name
  name=$(unique_name "it-microvm")

  assert_create_start_stop_delete_works "$(microvm_spec_yaml "$name" "$FIXTURE_ROOTFS_NAME" "$FIXTURE_KERNEL_NAME" "$TEST_NETWORK_ID")"
}

@test "force deleting a microvm that was never started works" {
  local name
  name=$(unique_name "it-microvm")

  assert_force_delete_without_start_works "$(microvm_spec_yaml "$name" "$FIXTURE_ROOTFS_NAME" "$FIXTURE_KERNEL_NAME" "$TEST_NETWORK_ID")"
}
