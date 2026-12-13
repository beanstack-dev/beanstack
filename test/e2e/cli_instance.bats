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

  TEST_NETWORK_NAME=$(unique_name "it-cli-inst-net")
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

create_test_container() {
  local name="$1"
  create_instance_from_spec "$(container_spec_yaml "$name" "$FIXTURE_IMAGE_NAME" "$TEST_NETWORK_ID")"
}

@test "create returns the id and the instance appears in list" {
  local name
  name=$(unique_name it-cli-inst)

  run create_test_container "$name"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  run beanstack instance list -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r --arg id "$TEST_INSTANCE_ID" '.instances[] | select(.id == $id) | .name')" "$name"
  assert_equal "$(echo "$output" | jq -r --arg id "$TEST_INSTANCE_ID" '.instances[] | select(.id == $id) | .kind')" "container"
}

@test "list --type filters by kind" {
  run create_test_container "$(unique_name it-cli-inst)"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  run beanstack instance list --type container -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r --arg id "$TEST_INSTANCE_ID" '[.instances[] | select(.id == $id)] | length')" "1"

  run beanstack instance list --type vm -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r --arg id "$TEST_INSTANCE_ID" '[.instances[] | select(.id == $id)] | length')" "0"
}

@test "an unknown list --type is rejected at parse time" {
  run beanstack instance list --type potato
  assert_failure
  assert_output --partial "unknown instance kind"
}

@test "inspect reports the spec" {
  local name
  name=$(unique_name it-cli-inst)

  run create_test_container "$name"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  run beanstack instance inspect "$TEST_INSTANCE_ID" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.name')" "$name"
  assert_equal "$(echo "$output" | jq -r '.kind')" "container"
  assert_equal "$(echo "$output" | jq -r '.resources.cpu')" "1"
  assert_equal "$(echo "$output" | jq -r '.networks[0].id')" "$TEST_NETWORK_ID"
}

@test "a network can be referenced by name" {
  local name
  name=$(unique_name it-cli-inst)

  run create_instance_from_spec "$(container_spec_yaml_with_networks "$name" "$FIXTURE_IMAGE_NAME" "  - name: $TEST_NETWORK_NAME")"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  run beanstack instance inspect "$TEST_INSTANCE_ID" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.networks[0].id')" "$TEST_NETWORK_ID"
  assert_equal "$(echo "$output" | jq -r '.networks[0].name')" "$TEST_NETWORK_NAME"
}

@test "a network reference carrying both an id and a name is rejected" {
  local networks
  networks="  - id: $TEST_NETWORK_ID
    name: $TEST_NETWORK_NAME"

  run create_instance_from_spec "$(container_spec_yaml_with_networks "$(unique_name it-cli-inst)" "$FIXTURE_IMAGE_NAME" "$networks")"
  assert_failure
  assert_output --partial "networks[0]: must specify only one of id or name"
}

@test "a network reference carrying neither an id nor a name is rejected" {
  run create_instance_from_spec "$(container_spec_yaml_with_networks "$(unique_name it-cli-inst)" "$FIXTURE_IMAGE_NAME" "  - addresses: []")"
  assert_failure
  assert_output --partial "networks[0]: must specify id or name"
}

@test "a server side field violation reaches the user" {
  run create_instance_from_spec "$(container_spec_yaml "$(unique_name it-cli-inst)" "$FIXTURE_IMAGE_NAME" "$TEST_NETWORK_ID")" --id not-a-uuid
  assert_failure
  assert_output --partial "id: must be a valid uuid"
}

@test "status reports a state" {
  run create_test_container "$(unique_name it-cli-inst)"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  run beanstack instance status "$TEST_INSTANCE_ID" -o json
  assert_success
  [ -n "$(echo "$output" | jq -r '.currentState')" ]
}

@test "instance commands without an identifier are usage errors" {
  local sub
  for sub in inspect status start stop restart delete; do
    run beanstack instance "$sub"
    assert_failure
    assert_output --partial "identifier is required"
  done
}

@test "create --timeout without --wait is a usage error" {
  run beanstack instance create --timeout 1m
  assert_failure
  assert_output --partial "--timeout only applies with --wait"
}

@test "deleting an unknown instance fails" {
  run beanstack instance delete "$(unique_name it-cli-ghost)"
  assert_failure
}
