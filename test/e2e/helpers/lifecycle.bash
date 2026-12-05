assert_create_and_delete_works() {
  local spec="$1"

  run create_instance_from_spec "$spec"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')
  [ -n "$TEST_INSTANCE_ID" ]

  run beanstack instance delete "$TEST_INSTANCE_ID"
  assert_success
  TEST_INSTANCE_ID=""
}

assert_delete_while_running_requires_force() {
  local spec="$1"

  run create_instance_from_spec "$spec" --start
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

assert_create_start_stop_delete_works() {
  local spec="$1"

  run create_instance_from_spec "$spec" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_current_state "$TEST_INSTANCE_ID" "Running" 90

  run beanstack instance stop "$TEST_INSTANCE_ID"
  assert_success

  wait_for_current_state "$TEST_INSTANCE_ID" "Stopped" 60

  run beanstack instance delete "$TEST_INSTANCE_ID"
  assert_success
  TEST_INSTANCE_ID=""
}

assert_force_delete_without_start_works() {
  local spec="$1"

  run create_instance_from_spec "$spec"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  run beanstack instance delete "$TEST_INSTANCE_ID" --force
  assert_success
  TEST_INSTANCE_ID=""
}
