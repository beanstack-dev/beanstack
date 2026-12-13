# bats file_tags=parallel

load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/fixtures'
load 'helpers/lifecycle'

setup_file() {
  ensure_fixture_container_image > "$BATS_FILE_TMPDIR/fixture_image_name"
}

setup() {
  FIXTURE_IMAGE_NAME=$(cat "$BATS_FILE_TMPDIR/fixture_image_name")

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

@test "creating a container and deleting it works" {
  local name
  name=$(unique_name "it-container")

  assert_create_and_delete_works "$(container_spec_yaml "$name" "$FIXTURE_IMAGE_NAME" "$TEST_NETWORK_ID")"
}

@test "deleting a running container without --force fails, with --force succeeds" {
  local name
  name=$(unique_name "it-container")

  assert_delete_while_running_requires_force "$(container_spec_yaml "$name" "$FIXTURE_IMAGE_NAME" "$TEST_NETWORK_ID")"
}

@test "creating, starting, stopping, and deleting a container works" {
  local name
  name=$(unique_name "it-container")

  assert_create_start_stop_delete_works "$(container_spec_yaml "$name" "$FIXTURE_IMAGE_NAME" "$TEST_NETWORK_ID")"
}

@test "force deleting a container that was never started works" {
  local name
  name=$(unique_name "it-container")

  assert_force_delete_without_start_works "$(container_spec_yaml "$name" "$FIXTURE_IMAGE_NAME" "$TEST_NETWORK_ID")"
}
