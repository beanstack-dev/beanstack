# bats file_tags=parallel

load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/fixtures'
load 'helpers/guest'
load 'helpers/volume'

setup_file() {
  ensure_fixture_vm_image > "$BATS_FILE_TMPDIR/fixture_vm_image"
  ensure_guest_ssh_key
}

setup() {
  FIXTURE_VM_IMAGE=$(cat "$BATS_FILE_TMPDIR/fixture_vm_image")

  GUEST_SUBNET_PREFIX=$(unique_guest_subnet_prefix)
  GUEST_ADDRESS="${GUEST_SUBNET_PREFIX}.10"

  TEST_NETWORK_NAME=$(unique_name "it-guest")
  run beanstack network create --name "$TEST_NETWORK_NAME" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --nat --subnet "${GUEST_SUBNET_PREFIX}.0/24" --ipam manual -o json
  assert_success
  TEST_NETWORK_ID=$(echo "$output" | jq -r '.id')

  TEST_INSTANCE_ID=""
  TEST_VOLUME_ID=""
  TEST_POOL_ID=""
  DHCP6_NETWORK_ID=""
}

teardown() {
  if [[ -n "$TEST_INSTANCE_ID" ]]; then
    beanstack instance delete "$TEST_INSTANCE_ID" --force >/dev/null 2>&1 || true
  fi
  if [[ -n "$TEST_VOLUME_ID" ]]; then
    delete_volume_and_wait "$TEST_VOLUME_ID"
  fi
  if [[ -n "$TEST_POOL_ID" ]]; then
    beanstack pool delete "$TEST_POOL_ID" >/dev/null 2>&1 || true
  fi
  beanstack network delete "$TEST_NETWORK_ID" >/dev/null 2>&1 || true
  if [[ -n "$DHCP6_NETWORK_ID" ]]; then
    beanstack network delete "$DHCP6_NETWORK_ID" >/dev/null 2>&1 || true
  fi
}

pool_status() {
  local id="$1"
  beanstack pool inspect "$id" -o json 2>/dev/null | jq -r '.status'
}

volume_status() {
  local id="$1"
  beanstack volume inspect "$id" -o json 2>/dev/null | jq -r '.status'
}

wait_for_pool_ready() {
  local id="$1" waited=0
  while [[ "$(pool_status "$id")" != "ready" ]]; do
    if (( waited >= 30 )); then
      echo "timed out waiting for pool $id to become ready" >&2
      return 1
    fi
    sleep 1
    waited=$((waited + 1))
  done
}

wait_for_volume_ready() {
  local id="$1" waited=0
  while [[ "$(volume_status "$id")" != "ready" ]]; do
    if (( waited >= 30 )); then
      echo "timed out waiting for volume $id to become ready" >&2
      return 1
    fi
    sleep 1
    waited=$((waited + 1))
  done
}

@test "the host can ssh into a vm and the guest resolves the gateway over the macvtap" {
  local name
  name=$(unique_name it-guest-vm)
  run create_instance_from_spec "$(sshable_vm_spec_yaml "$name" "$FIXTURE_VM_IMAGE" "$TEST_NETWORK_ID" "$GUEST_SUBNET_PREFIX")" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_ssh "$GUEST_ADDRESS"

  run guest_ssh "$GUEST_ADDRESS" "ip neigh show ${GUEST_SUBNET_PREFIX}.1"
  assert_success
  assert_output --partial "lladdr"

  run guest_ssh "$GUEST_ADDRESS" "hostname"
  assert_success
  assert_output "$name"
}

@test "a block volume is visible in the guest under its serial" {
  local serial="itguest$RANDOM"

  local out
  out=$(beanstack pool create --name "$(unique_name it-guest-pool)" --driver local -o json)
  TEST_POOL_ID=$(echo "$out" | jq -r '.id')
  wait_for_pool_ready "$TEST_POOL_ID"

  out=$(beanstack volume create --pool "$TEST_POOL_ID" --size 1Gi --content block --serial "$serial" -o json)
  TEST_VOLUME_ID=$(echo "$out" | jq -r '.id')
  wait_for_volume_ready "$TEST_VOLUME_ID"

  run create_instance_from_spec "$(sshable_vm_spec_yaml "$(unique_name it-guest-vm)" "$FIXTURE_VM_IMAGE" "$TEST_NETWORK_ID" "$GUEST_SUBNET_PREFIX")"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  run beanstack volume attach "$TEST_VOLUME_ID" "$TEST_INSTANCE_ID"
  assert_success

  run beanstack instance start "$TEST_INSTANCE_ID"
  assert_success

  wait_for_guest_ssh "$GUEST_ADDRESS"

  run guest_ssh "$GUEST_ADDRESS" "ls /dev/disk/by-id/"
  assert_success
  assert_output --partial "$serial"

  run beanstack instance stop "$TEST_INSTANCE_ID"
  assert_success
  wait_for_current_state "$TEST_INSTANCE_ID" "Stopped" 60

  run beanstack volume detach "$TEST_VOLUME_ID"
  assert_success
}

@test "a guest with no static configuration gets its allocated address over dhcpv6" {
  local vlan prefix name pubkey allocated
  vlan=$(unique_vlan_id)
  prefix=$(printf 'fd00:d6cb:%x' "$vlan")
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")

  run beanstack network create --name "$(unique_name it-dhcp6)" --transport vlan --vlan-id "$vlan" \
    --nat --subnet "${prefix}::/64" -o json
  assert_success
  DHCP6_NETWORK_ID=$(echo "$output" | jq -r '.id')

  name=$(unique_name it-dhcp6-vm)
  run create_instance_from_spec "$(cat <<SPEC
kind: vm
name: ${name}
arch: x86_64
image: ${FIXTURE_VM_IMAGE}
resources:
  cpu: 1
  memory: 512M
  disk: 8G
networks:
  - id: ${DHCP6_NETWORK_ID}
vm:
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: ${GUEST_SSH_USER}
          shell: /bin/bash
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "en*"
          accept-ra: true
          dhcp6: true
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  allocated=$(beanstack instance inspect "$TEST_INSTANCE_ID" -o json | jq -r '.networks[0].addresses[0]')
  [ -n "$allocated" ]
  [ "$allocated" != "null" ]

  wait_for_guest_ssh "$allocated" 300

  run guest_ssh "$allocated" "ip -o -6 addr show scope global"
  assert_success
  assert_output --partial "${allocated}/"
}
