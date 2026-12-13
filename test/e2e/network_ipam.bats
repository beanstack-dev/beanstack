# bats file_tags=parallel

load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/fixtures'
load 'helpers/lifecycle'
load 'helpers/network'

setup_file() {
  ensure_fixture_container_image > "$BATS_FILE_TMPDIR/fixture_image_name"
}

setup() {
  FIXTURE_IMAGE_NAME=$(cat "$BATS_FILE_TMPDIR/fixture_image_name")
  CREATED_NETWORK_IDS=()
  TEST_INSTANCE_ID=""
}

teardown() {
  if [[ -n "$TEST_INSTANCE_ID" ]]; then
    beanstack instance delete "$TEST_INSTANCE_ID" --force >/dev/null 2>&1 || true
  fi
  delete_remembered_networks
}

@test "an unmanaged network needs no subnet" {
  run create_test_network --ipam unmanaged
  assert_success

  remember_network_from_output "$output"

  assert_equal "$(network_field "$NETWORK_ID" ipam_mode)" "unmanaged"
  assert_equal "$(network_field "$NETWORK_ID" subnet)" ""
  assert_equal "$(network_field "$NETWORK_ID" nat_enabled)" "false"
}

@test "an unmanaged network rejects a subnet" {
  run create_test_network --ipam unmanaged --subnet 10.66.1.0/24
  assert_failure
  assert_output --partial "invalid_argument"
}

@test "an unmanaged network rejects nat" {
  run create_test_network --ipam unmanaged --nat --subnet 10.66.2.0/24
  assert_failure
  assert_output --partial "invalid_argument"
}

@test "auto ipam requires a subnet" {
  run create_test_network --ipam auto
  assert_failure
  assert_output --partial "invalid_argument"
}

@test "manual ipam needs no subnet" {
  run create_test_network --ipam manual
  assert_success

  remember_network_from_output "$output"

  assert_equal "$(network_field "$NETWORK_ID" ipam_mode)" "manual"
}

@test "nat requires a subnet" {
  run create_test_network --nat
  assert_failure
  assert_output --partial "--subnet is required when --nat is set"
}

@test "a subnet that is not a cidr is rejected" {
  run create_test_network --subnet not-a-cidr
  assert_failure
  assert_output --partial "invalid_argument"
}

@test "ipam mode defaults to auto when a subnet is set" {
  run create_test_network --subnet 10.66.3.0/24
  assert_success

  remember_network_from_output "$output"

  assert_equal "$(network_field "$NETWORK_ID" ipam_mode)" "auto"
}

@test "ipam mode defaults to manual when no subnet is set" {
  run create_test_network
  assert_success

  remember_network_from_output "$output"

  assert_equal "$(network_field "$NETWORK_ID" ipam_mode)" "manual"
}

@test "an unknown ipam mode is rejected by the cli" {
  run create_test_network --ipam bogus
  assert_failure
  assert_output --partial "expected auto, manual or unmanaged"
}

@test "a container can attach to an unmanaged network" {
  run create_test_network --ipam unmanaged
  assert_success
  remember_network_from_output "$output"

  run create_instance_from_spec "$(container_spec_yaml "$(unique_name it-unmanaged)" "$FIXTURE_IMAGE_NAME" "$NETWORK_ID")"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')
}

@test "a vm can attach to an unmanaged network" {
  run create_test_network --ipam unmanaged
  assert_success
  remember_network_from_output "$output"

  run create_instance_from_spec "$(vm_spec_yaml "$(unique_name it-unmanaged)" "$(ensure_fixture_vm_image)" "$NETWORK_ID")"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')
}
