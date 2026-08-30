load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/network'
load 'helpers/fixtures'

setup() {
  CREATED_NETWORK_IDS=()
  CREATED_VIP_IDS=()
}

teardown() {
  local id
  for id in "${CREATED_VIP_IDS[@]}"; do
    beanstack vip delete "$id" >/dev/null 2>&1 || true
  done
  delete_remembered_networks
}

vip_field() {
  local id="$1" field="$2"
  beanstack vip inspect "$id" -o json 2>/dev/null | jq -r ".${field}"
}

remember_vip_from_output() {
  VIP_ID=$(echo "$1" | jq -r '.id')
  CREATED_VIP_IDS+=("$VIP_ID")
}

create_vip_network() {
  run beanstack network create --name "$(unique_name it-vip-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --subnet "$1" -o json
  assert_success
  remember_network_from_output "$output"
}

@test "a scoped vip auto-allocates from the subnet and is born ready" {
  create_vip_network 10.240.0.0/24

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" -o json
  assert_success
  remember_vip_from_output "$output"

  local address
  address=$(echo "$output" | jq -r '.address')
  [[ "$address" == 10.240.0.* ]]

  assert_equal "$(vip_field "$VIP_ID" status)" "ready"
  assert_equal "$(vip_field "$VIP_ID" network_id)" "$NETWORK_ID"
  assert_equal "$(vip_field "$VIP_ID" address)" "$address"
}

@test "a scoped vip with an explicit address round-trips by name" {
  create_vip_network 10.241.0.0/24

  local name
  name=$(unique_name it-vip)
  run beanstack vip create --name "$name" --network "$NETWORK_ID" --address 10.241.0.77 -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip inspect "$name" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.address')" "10.241.0.77"
}

@test "an external vip requires an address" {
  run beanstack vip create --name "$(unique_name it-vip)"
  assert_failure
  assert_output --partial "must be set for an external vip"
}

@test "an external vip is a pure record and duplicates are refused" {
  local name
  name=$(unique_name it-vip-ext)
  run beanstack vip create --name "$name" --address 203.0.113.9 -o json
  assert_success
  remember_vip_from_output "$output"

  assert_equal "$(vip_field "$VIP_ID" network_id)" "null"
  assert_equal "$(vip_field "$VIP_ID" status)" "ready"

  run beanstack vip create --name "$(unique_name it-vip-ext2)" --address 203.0.113.9
  assert_failure
}

@test "a vip needs a name" {
  run beanstack vip create --address 203.0.113.10
  assert_failure
  assert_output --partial "name: must not be empty"
}

@test "a vip address may not collide with an allocation and vice versa" {
  create_vip_network 10.242.0.0/24

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" --address 10.242.0.50 -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip create --name "$(unique_name it-vip2)" --network "$NETWORK_ID" --address 10.242.0.50
  assert_failure
  assert_output --partial "already a vip"
}

@test "vips on unmanaged networks are refused" {
  run beanstack network create --name "$(unique_name it-vip-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --ipam unmanaged -o json
  assert_success
  remember_network_from_output "$output"

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" --address 10.243.0.5
  assert_failure
  assert_output --partial "unmanaged"
}

@test "the gateway address is refused for a scoped vip" {
  create_vip_network 10.244.0.0/24

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" --address 10.244.0.1
  assert_failure
  assert_output --partial "gateway"
}

@test "a network with vips refuses deletion" {
  create_vip_network 10.245.0.0/24

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack network delete "$NETWORK_ID"
  assert_failure

  run beanstack vip delete "$VIP_ID"
  assert_success

  run beanstack network delete "$NETWORK_ID"
  assert_success
}

@test "a deleted vip disappears from list" {
  local name
  name=$(unique_name it-vip-gone)
  run beanstack vip create --name "$name" --address 203.0.113.11 -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip delete "$name"
  assert_success

  run beanstack vip list -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r --arg id "$VIP_ID" '[.vips[] | select(.id == $id)] | length')" "0"
}

@test "a fixed allocation is refused at a vip's address" {
  local image
  image=$(ensure_fixture_container_image)

  run beanstack network create --name "$(unique_name it-vip-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --subnet 10.246.0.0/24 --ipam manual -o json
  assert_success
  remember_network_from_output "$output"

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" --address 10.246.0.60 -o json
  assert_success
  remember_vip_from_output "$output"

  run bash -c "echo 'kind: container
name: $(unique_name it-vip-clash)
arch: x86_64
image: ${image}
resources:
  cpu: 1
  memory: 256M
  disk: 1G
networks:
  - id: ${NETWORK_ID}
    addresses:
      - 10.246.0.60
container:
  process:
    args:
      - /bin/sleep
      - \"3600\"
    cwd: /
    terminal: false
    noNewPrivileges: true' | beanstack instance create --spec-file -"
  assert_failure
  assert_output --partial "already a vip"
}

@test "a released allocation is reused when a vip claims its address" {
  local image
  image=$(ensure_fixture_container_image)

  create_vip_network 10.247.0.0/24

  local instance_id
  instance_id=$(echo "kind: container
name: $(unique_name it-vip-orphan)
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
      - /bin/sleep
      - \"3600\"
    cwd: /
    terminal: false
    noNewPrivileges: true" | beanstack instance create --spec-file - --wait -o json | jq -r '.id')
  [ -n "$instance_id" ]

  run beanstack instance delete "$instance_id"
  assert_success

  local name
  name=$(unique_name it-vip)
  run beanstack vip create --name "$name" --network "$NETWORK_ID" --address 10.247.0.2 -o json
  assert_success
  remember_vip_from_output "$output"

  assert_equal "$(vip_field "$name" address)" "10.247.0.2"
  assert_equal "$(vip_field "$name" status)" "ready"
}
