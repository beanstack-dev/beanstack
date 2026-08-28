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

place_container_on_network() {
  local network_id="$1" before after

  before=$(nic_device_names)

  run create_instance_from_spec "$(container_spec_yaml "$(unique_name it-dp)" "$FIXTURE_IMAGE_NAME" "$network_id")"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  after=$(nic_device_names)
  ADAPTER_KEY=$(adapter_key_added_by "$before" "$after")

  assert_equal "$(echo "$ADAPTER_KEY" | wc -l)" "1"
  [ -n "$ADAPTER_KEY" ]
}

@test "an instance on a managed network gets the arp responder on its adapter" {
  run create_test_network --ipam manual
  assert_success
  remember_network_from_output "$output"

  place_container_on_network "$NETWORK_ID"

  run device_has_xdp_program "vth_$ADAPTER_KEY"
  assert_success
}

@test "an instance on an unmanaged network gets no arp responder on its adapter" {
  run create_test_network --ipam unmanaged
  assert_success
  remember_network_from_output "$output"

  place_container_on_network "$NETWORK_ID"

  run device_has_xdp_program "vth_$ADAPTER_KEY"
  assert_failure
}
