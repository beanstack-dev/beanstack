# bats file_tags=parallel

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

@test "inspect resolves the network by name" {
  local name
  name=$(unique_name it-cli-net)

  run beanstack network create --name "$name" --transport vlan --vlan-id "$(unique_vlan_id)" -o json
  assert_success
  remember_network_from_output "$output"

  run beanstack network inspect "$name" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.id')" "$NETWORK_ID"
  assert_equal "$(echo "$output" | jq -r '.name')" "$name"
}

@test "inspecting an unknown network fails" {
  run beanstack network inspect "$(unique_name it-cli-net-ghost)"
  assert_failure
}

@test "inspect without an identifier is a usage error" {
  run beanstack network inspect
  assert_failure
  assert_output --partial "identifier is required"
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

@test "dns mode defaults to default with no nameservers" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" -o json
  assert_success
  remember_network_from_output "$output"

  assert_equal "$(network_field "$NETWORK_ID" dns_mode)" "default"
  assert_equal "$(network_field "$NETWORK_ID" 'dns_nameservers | length')" "0"
}

@test "--dns-nameservers derives custom mode and round-trips through list" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --subnet 10.213.0.0/24 --dns-nameservers 1.1.1.1,8.8.8.8 -o json
  assert_success
  remember_network_from_output "$output"

  assert_equal "$(network_field "$NETWORK_ID" dns_mode)" "custom"
  assert_equal "$(network_field "$NETWORK_ID" 'dns_nameservers | join(",")')" "1.1.1.1,8.8.8.8"
}

@test "an ipv6 nameserver is rejected" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --subnet 10.214.0.0/24 --dns-nameservers 2606:4700:4700::1111
  assert_failure
  assert_output --partial "must be a valid IPv4 address"
}

@test "--dns-mode none round-trips through list" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --dns-mode none -o json
  assert_success
  remember_network_from_output "$output"

  assert_equal "$(network_field "$NETWORK_ID" dns_mode)" "none"
}

@test "custom dns mode without nameservers is rejected" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --subnet 10.215.0.0/24 --dns-mode custom
  assert_failure
  assert_output --partial "must not be empty when dns_mode is DNS_MODE_CUSTOM"
}

@test "nameservers without custom dns mode are rejected" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --subnet 10.216.0.0/24 --dns-mode none --dns-nameservers 1.1.1.1
  assert_failure
  assert_output --partial "must be empty unless dns_mode is DNS_MODE_CUSTOM"
}

@test "an invalid nameserver address is rejected" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --subnet 10.217.0.0/24 --dns-nameservers not-an-ip
  assert_failure
  assert_output --partial "must be a valid IPv4 address"
}

@test "a duplicate nameserver is rejected" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --subnet 10.218.0.0/24 --dns-nameservers 1.1.1.1,1.1.1.1
  assert_failure
  assert_output --partial "duplicate nameserver"
}

@test "custom dns on a network without a subnet is rejected" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --dns-nameservers 1.1.1.1
  assert_failure
  assert_output --partial "must not be DNS_MODE_CUSTOM when subnet is empty"
}

@test "dns configuration on an unmanaged network is rejected" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --ipam unmanaged --dns-mode none
  assert_failure
  assert_output --partial "must be DNS_MODE_DEFAULT when ipam_mode is IPAM_MODE_UNMANAGED"
}

@test "an unknown dns mode is rejected" {
  run beanstack network create --name "$(unique_name it-cli-net)" --dns-mode carrier-pigeon
  assert_failure
  assert_output --partial "unknown --dns-mode"
}

load 'helpers/fixtures'

@test "a container on a custom dns network boots with the nameservers in resolv.conf" {
  local image name
  image=$(ensure_fixture_container_image)
  name=$(unique_name it-dns-guest)

  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --subnet 10.221.0.0/24 --dns-nameservers 1.1.1.1,9.9.9.9 -o json
  assert_success
  remember_network_from_output "$output"

  INSTANCE_ID=$(cat <<SPEC | beanstack instance create --spec-file - --wait --start -o json | jq -r '.id'
kind: container
name: ${name}
arch: x86_64
image: ${image}
resources:
  cpu: 1
  memory: 256M
  disk: 1G
networks:
  - id: ${NETWORK_ID}
container:
  process:
    args:
      - "/bin/sh"
      - "-c"
      - "grep -q 'nameserver 1.1.1.1' /etc/resolv.conf && grep -q 'nameserver 9.9.9.9' /etc/resolv.conf && sleep 3600"
    cwd: /
    terminal: false
    noNewPrivileges: true
SPEC
)
  [ -n "$INSTANCE_ID" ]

  wait_for_current_state "$INSTANCE_ID" "Running" 90

  sleep 3
  run beanstack instance status "$INSTANCE_ID" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.currentState')" "Running"

  beanstack instance delete "$INSTANCE_ID" --force >/dev/null 2>&1 || true
}

@test "a local transport network round-trips with a node and no vlan id" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport local -o json
  assert_success
  remember_network_from_output "$output"

  assert_equal "$(network_field "$NETWORK_ID" transport)" "local"
}

@test "local transport rejects --vlan-id" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport local --vlan-id 5
  assert_failure
  assert_output --partial "--vlan-id only applies"
}

@test "a vlan id above 4094 is rejected" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id 5000
  assert_failure
  assert_output --partial "must be between 1 and 4094"
}

@test "--node is rejected for fabric transports" {
  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" --node whatever
  assert_failure
  assert_output --partial "must be empty unless transport is local"
}

@test "a created network is born ready" {
  run beanstack network create --name "$(unique_name it-cli-net)" -o json
  assert_success
  remember_network_from_output "$output"

  assert_equal "$(network_field "$NETWORK_ID" status)" "ready"
}

@test "modify renames an empty network" {
  local name new_name
  name=$(unique_name it-cli-net)
  new_name=$(unique_name it-cli-net-renamed)

  run beanstack network create --name "$name" -o json
  assert_success
  remember_network_from_output "$output"

  run beanstack network modify "$name" --name "$new_name"
  assert_success

  assert_equal "$(network_field "$NETWORK_ID" name)" "$new_name"

  run beanstack network inspect "$name"
  assert_failure
}

@test "modify changes dns in place and converges to ready" {
  run beanstack network create --name "$(unique_name it-cli-net)" --subnet 10.229.0.0/24 --dns-nameservers 9.9.9.9 -o json
  assert_success
  remember_network_from_output "$output"

  run beanstack network modify "$NETWORK_ID" --dns-nameservers 1.1.1.1,8.8.8.8
  assert_success

  assert_equal "$(network_field "$NETWORK_ID" dns_mode)" "custom"
  assert_equal "$(network_field "$NETWORK_ID" dns_nameservers[0])" "1.1.1.1"
  assert_equal "$(network_field "$NETWORK_ID" dns_nameservers[1])" "8.8.8.8"

  wait_for_network_status "$NETWORK_ID" ready
  assert_equal "$(network_field "$NETWORK_ID" status_error)" "null"
}

@test "modify can turn dns off" {
  run beanstack network create --name "$(unique_name it-cli-net)" --subnet 10.230.0.0/24 --dns-nameservers 9.9.9.9 -o json
  assert_success
  remember_network_from_output "$output"

  run beanstack network modify "$NETWORK_ID" --dns-mode none
  assert_success

  assert_equal "$(network_field "$NETWORK_ID" dns_mode)" "none"
  assert_equal "$(network_field "$NETWORK_ID" dns_nameservers | jq -r 'length')" "0"
  wait_for_network_status "$NETWORK_ID" ready
}

@test "modify with no flags is a usage error" {
  run beanstack network create --name "$(unique_name it-cli-net)" -o json
  assert_success
  remember_network_from_output "$output"

  run beanstack network modify "$NETWORK_ID"
  assert_failure
  assert_output --partial "nothing to modify"
}

@test "custom dns is refused on a network without a subnet" {
  run beanstack network create --name "$(unique_name it-cli-net)" -o json
  assert_success
  remember_network_from_output "$output"

  run beanstack network modify "$NETWORK_ID" --dns-nameservers 1.1.1.1
  assert_failure
  assert_output --partial "needs a network with a subnet"
}

@test "dns changes are refused on an unmanaged network" {
  run beanstack network create --name "$(unique_name it-cli-net)" --ipam unmanaged -o json
  assert_success
  remember_network_from_output "$output"

  run beanstack network modify "$NETWORK_ID" --dns-mode none
  assert_failure
  assert_output --partial "unmanaged"
}

@test "renaming a network with an attached instance is refused" {
  local name image
  name=$(unique_name it-cli-net-cont)
  image=$(ensure_fixture_container_image)

  run beanstack network create --name "$(unique_name it-cli-net)" --transport vlan --vlan-id "$(unique_vlan_id)" -o json
  assert_success
  remember_network_from_output "$output"

  INSTANCE_ID=$(cat <<SPEC | beanstack instance create --spec-file - --wait -o json | jq -r '.id'
kind: container
name: ${name}
arch: x86_64
image: ${image}
resources:
  cpu: 1
  memory: 256M
  disk: 1G
networks:
  - id: ${NETWORK_ID}
container:
  process:
    args:
      - "/bin/sh"
    cwd: /
    terminal: false
    noNewPrivileges: true
SPEC
)
  [ -n "$INSTANCE_ID" ]

  run beanstack network modify "$NETWORK_ID" --name "$(unique_name it-cli-net-renamed)"
  assert_failure
  assert_output --partial "attached instances"

  run beanstack network modify "$NETWORK_ID" --dns-mode none
  assert_success
  wait_for_network_status "$NETWORK_ID" ready

  beanstack instance delete "$INSTANCE_ID" --force >/dev/null 2>&1 || true
}
