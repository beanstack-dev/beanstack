load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/fixtures'

setup_file() {
  ensure_fixture_image > "$BATS_FILE_TMPDIR/fixture_image_name"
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

@test "creating a vm and deleting it works" {
  local name
  name=$(unique_name "it-vm")

  run create_instance "$name" "$FIXTURE_IMAGE_NAME" "$TEST_NETWORK_ID"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')
  [ -n "$TEST_INSTANCE_ID" ]

  run beanstack instance delete "$TEST_INSTANCE_ID"
  assert_success
  TEST_INSTANCE_ID=""
}

@test "deleting a running vm without --force fails, with --force succeeds" {
  local name
  name=$(unique_name "it-vm")

  run create_instance "$name" "$FIXTURE_IMAGE_NAME" "$TEST_NETWORK_ID" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_current_state "$TEST_INSTANCE_ID" "Running" 90

  run beanstack instance delete "$TEST_INSTANCE_ID"
  assert_failure
  assert_output --partial "not stopped"

  run beanstack instance delete "$TEST_INSTANCE_ID" --force
  assert_success
  TEST_INSTANCE_ID=""
}
