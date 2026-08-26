load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/network'

setup() {
  CREATED_NETWORK_IDS=()
}

teardown() {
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
  assert_output --partial "InvalidArgument"
}

@test "an unmanaged network rejects nat" {
  run create_test_network --ipam unmanaged --nat --subnet 10.66.2.0/24
  assert_failure
  assert_output --partial "InvalidArgument"
}

@test "auto ipam requires a subnet" {
  run create_test_network --ipam auto
  assert_failure
  assert_output --partial "InvalidArgument"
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
  assert_output --partial "InvalidArgument"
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
