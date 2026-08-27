load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/network'

setup() {
  CREATED_NETWORK_IDS=()
}

teardown() {
  delete_remembered_networks
}

@test "a created vlan network appears in list with its name and transport" {
  local name vlan_id
  name=$(unique_name it-cli-net)
  vlan_id=$(unique_vlan_id)

  run beanstack network create --name "$name" --transport vlan --vlan-id "$vlan_id" -o json
  assert_success
  remember_network_from_output "$output"

  assert_equal "$(network_field "$NETWORK_ID" name)" "$name"
  assert_equal "$(network_field "$NETWORK_ID" transport)" "vlan($vlan_id)"
}

@test "the default transport is vxlan with a vtep fdb" {
  run beanstack network create --name "$(unique_name it-cli-net)" -o json
  assert_success
  remember_network_from_output "$output"

  assert_equal "$(network_field "$NETWORK_ID" transport)" "vxlan(vtep)"
}

@test "an evpn fdb round-trips through list" {
  run beanstack network create --name "$(unique_name it-cli-net)" --fdb evpn -o json
  assert_success
  remember_network_from_output "$output"

  assert_equal "$(network_field "$NETWORK_ID" transport)" "vxlan(evpn)"
}

@test "delete by name works" {
  local name
  name=$(unique_name it-cli-net)

  run beanstack network create --name "$name" --transport vlan --vlan-id "$(unique_vlan_id)" -o json
  assert_success
  remember_network_from_output "$output"

  run beanstack network delete "$name"
  assert_success

  assert_equal "$(network_field "$NETWORK_ID" name)" ""
}

@test "delete by id works" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" -o json
  assert_success
  remember_network_from_output "$output"

  run beanstack network delete "$NETWORK_ID"
  assert_success

  assert_equal "$(network_field "$NETWORK_ID" name)" ""
}

@test "deleting an unknown network fails" {
  run beanstack network delete "$(unique_name it-cli-ghost)"
  assert_failure
}

@test "delete without an identifier is a usage error" {
  run beanstack network delete
  assert_failure
  assert_output --partial "identifier is required"
}

@test "vlan transport requires --vlan-id" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan
  assert_failure
  assert_output --partial "--vlan-id is required"
}

@test "an unknown transport is rejected at parse time" {
  run beanstack network create --name x --transport carrier-pigeon
  assert_failure
  assert_output --partial "unknown transport"
}

@test "an unknown fdb is rejected" {
  run beanstack network create --name "$(unique_name it-cli-net)" --fdb flood
  assert_failure
  assert_output --partial "unknown --fdb"
}
