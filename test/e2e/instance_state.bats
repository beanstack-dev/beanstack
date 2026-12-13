# bats file_tags=parallel

load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/fixtures'

setup_file() {
  ensure_fixture_container_image > "$BATS_FILE_TMPDIR/fixture_image_name"
  ensure_fixture_rootfs > "$BATS_FILE_TMPDIR/fixture_rootfs_name"
  ensure_fixture_kernel > "$BATS_FILE_TMPDIR/fixture_kernel_name"
}

setup() {
  FIXTURE_IMAGE_NAME=$(cat "$BATS_FILE_TMPDIR/fixture_image_name")
  FIXTURE_ROOTFS_NAME=$(cat "$BATS_FILE_TMPDIR/fixture_rootfs_name")
  FIXTURE_KERNEL_NAME=$(cat "$BATS_FILE_TMPDIR/fixture_kernel_name")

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

@test "a never started instance converges to stopped without any event" {
  run create_instance_from_spec "$(container_spec_yaml "$(unique_name it-state)" "$FIXTURE_IMAGE_NAME" "$TEST_NETWORK_ID")"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_current_state "$TEST_INSTANCE_ID" "Stopped" 90
}

@test "a guest stopped behind the manager's back converges to stopped without any event" {
  run create_instance_from_spec "$(microvm_spec_yaml "$(unique_name it-state)" \
    "$FIXTURE_ROOTFS_NAME" "$FIXTURE_KERNEL_NAME" "$TEST_NETWORK_ID")" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_current_state "$TEST_INSTANCE_ID" "Running" 90

  run curl -s --unix-socket "/run/beanstack/microvms/${TEST_INSTANCE_ID}/api.sock" \
    -X PUT "http://localhost/api/v1/vm.shutdown"
  assert_success

  wait_for_current_state "$TEST_INSTANCE_ID" "Stopped" 180
}

@test "an instance whose agent record vanished can still be deleted" {
  run create_instance_from_spec "$(container_spec_yaml "$(unique_name it-state)" "$FIXTURE_IMAGE_NAME" "$TEST_NETWORK_ID")"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_current_state "$TEST_INSTANCE_ID" "Stopped" 90

  local node
  node=$(beanstack cluster sql --query "select id from nodes" -o json | jq -r '.[0].id')

  run beanstack cluster node sql "$node" --query "delete from network_adapters where container_id = '$TEST_INSTANCE_ID'"
  assert_success
  run beanstack cluster node sql "$node" --query "delete from containers where id = '$TEST_INSTANCE_ID'"
  assert_success

  run beanstack instance delete "$TEST_INSTANCE_ID"
  assert_success

  run beanstack instance list -o json
  assert_success
  refute_output --partial "$TEST_INSTANCE_ID"

  TEST_INSTANCE_ID=""
}
