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
  GUEST_MARKER=""
  choose_v6_network
}

teardown() {
  if [[ -n "$TEST_INSTANCE_ID" ]]; then
    beanstack instance delete "$TEST_INSTANCE_ID" --force >/dev/null 2>&1 || true
  fi
  delete_remembered_networks
}

place_v6_container() {
  GUEST_MARKER=$(( (RANDOM % 9000) + 100000 ))

  run create_instance_from_spec "$(cat <<SPEC
kind: container
name: $(unique_name it-v6)
arch: x86_64
image: ${FIXTURE_IMAGE_NAME}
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
      - "${GUEST_MARKER}"
    cwd: /
    terminal: false
    noNewPrivileges: true
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  GUEST_ADDRESS=$(beanstack instance inspect "$TEST_INSTANCE_ID" -o json | jq -r '.networks[0].addresses[0]')
  GUEST_PID=$(pgrep -f "sleep ${GUEST_MARKER}" | head -1)
}

@test "a v6 nat network brings up a gateway holding the subnet's first address" {
  run create_v6_test_network
  assert_success
  remember_network_from_output "$output"

  place_v6_container

  run ip -6 addr show dev "$V6_GATEWAY_DEVICE"
  assert_success
  assert_output --partial "$V6_GATEWAY"
}

@test "an instance on a v6 network is allocated an address from the subnet" {
  run create_v6_test_network
  assert_success
  remember_network_from_output "$output"

  place_v6_container

  assert_equal "$GUEST_ADDRESS" "$(printf 'fd00:beef:%x::2' "$V6_VLAN_ID")"
}

@test "the gateway holds a permanent neighbour for a v6 instance address" {
  run create_v6_test_network
  assert_success
  remember_network_from_output "$output"

  place_v6_container

  assert_equal "$(gateway_neighbour_state "$V6_GATEWAY_DEVICE" "$GUEST_ADDRESS")" "PERMANENT"
}

@test "an instance answers its gateway over v6" {
  run create_v6_test_network
  assert_success
  remember_network_from_output "$output"

  place_v6_container

  run timeout 15 ping -6 -c 3 -W 3 -I "$V6_GATEWAY_DEVICE" "$GUEST_ADDRESS"
  assert_success
}

@test "an instance resolves its gateway through the ndp responder" {
  run create_v6_test_network
  assert_success
  remember_network_from_output "$output"

  place_v6_container
  [ -n "$GUEST_PID" ]

  timeout 15 ping -6 -c 3 -W 3 -I "$V6_GATEWAY_DEVICE" "$GUEST_ADDRESS" >/dev/null

  local solicits advertisements
  solicits=$(guest_icmp6_counter "$GUEST_PID" Icmp6OutNeighborSolicits)
  advertisements=$(guest_icmp6_counter "$GUEST_PID" Icmp6InNeighborAdvertisements)

  [ "$solicits" -ge 1 ]
  [ "$advertisements" -ge 1 ]
}

@test "deleting an instance takes its gateway neighbour with it" {
  run create_v6_test_network
  assert_success
  remember_network_from_output "$output"

  place_v6_container
  assert_equal "$(gateway_neighbour_state "$V6_GATEWAY_DEVICE" "$GUEST_ADDRESS")" "PERMANENT"

  run beanstack instance delete "$TEST_INSTANCE_ID" --force
  assert_success
  TEST_INSTANCE_ID=""

  assert_equal "$(gateway_neighbour_state "$V6_GATEWAY_DEVICE" "$GUEST_ADDRESS")" ""
}

@test "a container is routed on-link to the metadata address over v6 and fetches its metadata" {
  run create_v6_test_network
  assert_success
  remember_network_from_output "$output"

  GUEST_MARKER=$(( (RANDOM % 9000) + 100000 ))

  run create_instance_from_spec "$(cat <<SPEC
kind: container
name: $(unique_name it-v6-meta)
arch: x86_64
image: ${FIXTURE_IMAGE_NAME}
resources:
  cpu: 1
  memory: 256M
  disk: 1G
networks:
  - id: ${NETWORK_ID}
container:
  process:
    args:
      - /bin/sh
      - -c
      - "wget -q -O- \"http://[${METADATA_V6_ADDRESS}]/cloud-init/no-cloud/\${BEANSTACK_INSTANCE_SERIAL_NUMBER}/meta-data\" && sleep ${GUEST_MARKER}"
    cwd: /
    terminal: false
    noNewPrivileges: true
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_current_state "$TEST_INSTANCE_ID" "Running" 90

  GUEST_PID=$(pgrep -f "sleep ${GUEST_MARKER}" | head -1)
  [ -n "$GUEST_PID" ]

  assert_equal "$(guest_ipv6_route_device "$GUEST_PID" "$METADATA_V6_ADDRESS" 80)" "eth0"

  sleep 5
  run beanstack instance status "$TEST_INSTANCE_ID" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.currentState')" "Running"
}

@test "a v6 nat network gets a router advertiser and loses it with the network" {
  run create_v6_test_network
  assert_success
  remember_network_from_output "$output"

  place_v6_container

  run systemctl is-active "beanstack-ra-${V6_VLAN_ID}.service"
  assert_success
  assert_output "active"

  run beanstack instance delete "$TEST_INSTANCE_ID" --force
  assert_success
  TEST_INSTANCE_ID=""

  run beanstack network delete "$NETWORK_ID"
  assert_success
  CREATED_NETWORK_IDS=()

  run systemctl is-active "beanstack-ra-${V6_VLAN_ID}.service"
  assert_failure
}

@test "the gateway holds the link local the advertiser sources from" {
  run create_v6_test_network
  assert_success
  remember_network_from_output "$output"

  place_v6_container

  run ip -6 addr show dev "$V6_GATEWAY_DEVICE"
  assert_success
  assert_output --partial "fe80::be:efff:fe00:"
}
