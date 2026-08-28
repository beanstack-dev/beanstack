load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/fixtures'
load 'helpers/guest'

setup_file() {
  ensure_fixture_rootfs > "$BATS_FILE_TMPDIR/fixture_rootfs"
  ensure_fixture_kernel > "$BATS_FILE_TMPDIR/fixture_kernel"
  ensure_guest_ssh_key
}

setup() {
  FIXTURE_ROOTFS=$(cat "$BATS_FILE_TMPDIR/fixture_rootfs")
  FIXTURE_KERNEL=$(cat "$BATS_FILE_TMPDIR/fixture_kernel")

  GUEST_SUBNET_PREFIX=$(unique_guest_subnet_prefix)
  GUEST_ADDRESS="${GUEST_SUBNET_PREFIX}.10"

  TEST_NETWORK_NAME=$(unique_name "it-guest-mvm")
  run beanstack network create --name "$TEST_NETWORK_NAME" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --nat --subnet "${GUEST_SUBNET_PREFIX}.0/24" --ipam manual -o json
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

start_sshable_microvm() {
  run create_instance_from_spec "$(sshable_microvm_spec_yaml \
    "$(unique_name it-guest-mvm)" "$FIXTURE_ROOTFS" "$FIXTURE_KERNEL" \
    "$TEST_NETWORK_ID" "$GUEST_SUBNET_PREFIX")" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_ssh "$GUEST_ADDRESS"
}

@test "the host can ssh into a microvm and the guest resolves the gateway over the macvtap" {
  start_sshable_microvm

  run guest_ssh "$GUEST_ADDRESS" "ip neigh show ${GUEST_SUBNET_PREFIX}.1"
  assert_success
  assert_output --partial "lladdr"
}

@test "cloud-init provisions the microvm guest" {
  start_sshable_microvm

  run guest_ssh "$GUEST_ADDRESS" "id -un"
  assert_success
  assert_output "beanstack"

  run guest_ssh "$GUEST_ADDRESS" "ls -l /etc/beanstack-write-files"
  assert_success
  assert_output --partial "-rw-r-----"

  run guest_ssh "$GUEST_ADDRESS" "grep -c nameserver /etc/resolv.conf"
  assert_success
  assert_output "1"
}

@test "runcmd runs once per instance in a microvm guest" {
  start_sshable_microvm

  run guest_ssh "$GUEST_ADDRESS" "cat /var/log/runcmd-stamp"
  assert_success
  local first="$output"
  [ -n "$first" ]

  run beanstack instance stop "$TEST_INSTANCE_ID"
  assert_success
  wait_for_current_state "$TEST_INSTANCE_ID" "Stopped" 60

  run beanstack instance start "$TEST_INSTANCE_ID"
  assert_success
  wait_for_guest_ssh "$GUEST_ADDRESS"

  run guest_ssh "$GUEST_ADDRESS" "cat /var/log/runcmd-stamp"
  assert_success
  assert_output "$first"
}

@test "the guest pty follows a mid-session terminal resize" {
  start_sshable_microvm

  run python3 "$BATS_TEST_DIRNAME/helpers/pty_resize.py" \
    "$BATS_FILE_TMPDIR/guest_key" "$GUEST_SSH_USER" "$GUEST_ADDRESS"
  assert_success
}
