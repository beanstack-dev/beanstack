load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/network'
load 'helpers/fixtures'
load 'helpers/vip'

setup() {
  CREATED_NETWORK_IDS=()
  CREATED_VIP_IDS=()
  CREATED_INSTANCE_IDS=()
}

teardown() {
  local id
  for id in "${CREATED_INSTANCE_IDS[@]}"; do
    beanstack instance delete "$id" >/dev/null 2>&1 || true
  done
  for id in "${CREATED_VIP_IDS[@]}"; do
    beanstack vip delete "$id" >/dev/null 2>&1 || true
  done
  delete_remembered_networks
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

create_attach_microvm() {
  local network_id="$1"
  local rootfs kernel name
  rootfs=$(ensure_fixture_rootfs)
  kernel=$(ensure_fixture_kernel)
  name=$(unique_name it-vip-mvm)
  INSTANCE_ID=$(echo "kind: microvm
name: ${name}
arch: x86_64
image: ${rootfs}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${network_id}
microvm:
  kernel: ${kernel}" | beanstack instance create --spec-file - --wait -o json | jq -r '.id')
  [ -n "$INSTANCE_ID" ]
  CREATED_INSTANCE_IDS+=("$INSTANCE_ID")
}

# bats test_tags=parallel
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

# bats test_tags=parallel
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

# bats test_tags=parallel
@test "an external vip requires an address" {
  run beanstack vip create --name "$(unique_name it-vip)"
  assert_failure
  assert_output --partial "must be set for an external vip"
}

# bats test_tags=parallel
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

# bats test_tags=parallel
@test "a vip needs a name" {
  run beanstack vip create --address 203.0.113.10
  assert_failure
  assert_output --partial "name: must not be empty"
}

# bats test_tags=parallel
@test "a vip address may not collide with an allocation and vice versa" {
  create_vip_network 10.242.0.0/24

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" --address 10.242.0.50 -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip create --name "$(unique_name it-vip2)" --network "$NETWORK_ID" --address 10.242.0.50
  assert_failure
  assert_output --partial "already a vip"
}

# bats test_tags=parallel
@test "parallel vip creates on one network all get distinct addresses" {
  create_vip_network 10.200.0.0/24

  local i
  for i in $(seq 1 8); do
    beanstack vip create --name "$(unique_name it-vip-race)" --network "$NETWORK_ID" -o json \
      >"$BATS_TEST_TMPDIR/race-$i.out" 2>&1 &
  done
  wait

  local ids=() addresses=()
  for i in $(seq 1 8); do
    run jq -r '.id' "$BATS_TEST_TMPDIR/race-$i.out"
    assert_success
    ids+=("$output")
    CREATED_VIP_IDS+=("$output")
  done

  for id in "${ids[@]}"; do
    addresses+=("$(beanstack vip inspect "$id" -o json | jq -r '.address')")
  done

  assert_equal "$(printf '%s\n' "${addresses[@]}" | sort -u | grep -c '^10\.200\.0\.')" "8"
}

# bats test_tags=parallel
@test "vips on unmanaged networks are refused" {
  run beanstack network create --name "$(unique_name it-vip-net)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --ipam unmanaged -o json
  assert_success
  remember_network_from_output "$output"

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" --address 10.243.0.5
  assert_failure
  assert_output --partial "IPAM_MODE_UNMANAGED"
}

# bats test_tags=parallel
@test "the gateway address is refused for a scoped vip" {
  create_vip_network 10.244.0.0/24

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" --address 10.244.0.1
  assert_failure
  assert_output --partial "gateway"
}

# bats test_tags=parallel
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

# bats test_tags=parallel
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

# bats test_tags=parallel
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

# bats test_tags=parallel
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

# bats test_tags=parallel
@test "attach and detach round-trip through holder and status" {
  create_vip_network 10.248.0.0/24
  create_attach_microvm "$NETWORK_ID"

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip attach "$VIP_ID" "$INSTANCE_ID"
  assert_success

  assert_equal "$(vip_field "$VIP_ID" holder_instance_id)" "$INSTANCE_ID"
  assert_equal "$(vip_field "$VIP_ID" status)" "ready"

  run beanstack vip detach "$VIP_ID" "$INSTANCE_ID"
  assert_success

  assert_equal "$(vip_field "$VIP_ID" holder_instance_id)" "null"
  assert_equal "$(vip_field "$VIP_ID" status)" "ready"
}

# bats test_tags=parallel
@test "attaching the held vip to the same instance again is a satisfied request" {
  create_vip_network 10.249.0.0/24
  create_attach_microvm "$NETWORK_ID"

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip attach "$VIP_ID" "$INSTANCE_ID"
  assert_success

  run beanstack vip attach "$VIP_ID" "$INSTANCE_ID" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.taken')" "false"
  assert_equal "$(vip_field "$VIP_ID" holder_instance_id)" "$INSTANCE_ID"
}

@test "a held vip refuses attach to another instance without take" {
  create_vip_network 10.250.0.0/24
  create_attach_microvm "$NETWORK_ID"
  local holder_id="$INSTANCE_ID"
  create_attach_microvm "$NETWORK_ID"
  local rival_id="$INSTANCE_ID"

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip attach "$VIP_ID" "$holder_id"
  assert_success

  run beanstack vip attach "$VIP_ID" "$rival_id"
  assert_failure
  assert_output --partial "attached to another instance"
  assert_equal "$(vip_field "$VIP_ID" holder_instance_id)" "$holder_id"
}

@test "take moves the vip and reports the takeover" {
  create_vip_network 10.251.0.0/24
  create_attach_microvm "$NETWORK_ID"
  local old_holder_id="$INSTANCE_ID"
  create_attach_microvm "$NETWORK_ID"
  local new_holder_id="$INSTANCE_ID"

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip attach "$VIP_ID" "$old_holder_id"
  assert_success

  run beanstack vip attach "$VIP_ID" "$new_holder_id" --take
  assert_success
  assert_output --partial "taken over from its previous holder"
  assert_equal "$(vip_field "$VIP_ID" holder_instance_id)" "$new_holder_id"
  assert_equal "$(vip_field "$VIP_ID" status)" "ready"
}

@test "detach naming an instance that does not hold the vip is satisfied and changes nothing" {
  create_vip_network 10.252.0.0/24
  create_attach_microvm "$NETWORK_ID"
  local holder_id="$INSTANCE_ID"
  create_attach_microvm "$NETWORK_ID"
  local bystander_id="$INSTANCE_ID"

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip attach "$VIP_ID" "$holder_id"
  assert_success

  run beanstack vip detach "$VIP_ID" "$bystander_id"
  assert_success
  assert_equal "$(vip_field "$VIP_ID" holder_instance_id)" "$holder_id"
}

# bats test_tags=parallel
@test "detaching an unattached vip is satisfied" {
  create_vip_network 10.253.0.0/24
  create_attach_microvm "$NETWORK_ID"

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip detach "$VIP_ID" "$INSTANCE_ID"
  assert_success
}

# bats test_tags=parallel
@test "an attached vip refuses deletion" {
  create_vip_network 10.254.0.0/24
  create_attach_microvm "$NETWORK_ID"

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip attach "$VIP_ID" "$INSTANCE_ID"
  assert_success

  run beanstack vip delete "$VIP_ID"
  assert_failure
  assert_output --partial "detach it first"
}

# bats test_tags=parallel
@test "attach refuses a container" {
  local image
  image=$(ensure_fixture_container_image)

  create_vip_network 10.255.0.0/24

  local container_id
  container_id=$(echo "kind: container
name: $(unique_name it-vip-ctr)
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
  [ -n "$container_id" ]
  CREATED_INSTANCE_IDS+=("$container_id")

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip attach "$VIP_ID" "$container_id"
  assert_failure
  assert_output --partial "containers"
}

# bats test_tags=parallel
@test "an external vip refuses attach" {
  create_vip_network 10.208.0.0/24
  create_attach_microvm "$NETWORK_ID"

  run beanstack vip create --name "$(unique_name it-vip)" --address 192.0.2.199 -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip attach "$VIP_ID" "$INSTANCE_ID"
  assert_failure
  assert_output --partial "external"
}

# bats test_tags=parallel
@test "attach refuses an instance with no adapter on the vip's network" {
  create_vip_network 10.209.0.0/24
  local vip_network_id="$NETWORK_ID"

  create_vip_network 10.210.0.0/24
  create_attach_microvm "$NETWORK_ID"

  run beanstack vip create --name "$(unique_name it-vip)" --network "$vip_network_id" -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip attach "$VIP_ID" "$INSTANCE_ID"
  assert_failure
  assert_output --partial "no adapter on the vip's network"
}

# bats test_tags=parallel
@test "the network flag is refused for a network-bound vip" {
  create_vip_network 10.211.0.0/24
  create_attach_microvm "$NETWORK_ID"

  run beanstack vip create --name "$(unique_name it-vip)" --network "$NETWORK_ID" -o json
  assert_success
  remember_vip_from_output "$output"

  run beanstack vip attach "$VIP_ID" "$INSTANCE_ID" --network "$NETWORK_ID"
  assert_failure
  assert_output --partial "bound to its network"
}
