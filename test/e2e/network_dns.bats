load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/fixtures'
load 'helpers/network'

setup_file() {
  ensure_fixture_container_image > "$BATS_FILE_TMPDIR/fixture_image_name"
}

setup() {
  FIXTURE_IMAGE_NAME=$(cat "$BATS_FILE_TMPDIR/fixture_image_name")
  NODE_ID=$(beanstack cluster sql --query "select id from nodes" -o json | jq -r '.[0].id')
  CREATED_INSTANCE_IDS=()
  CREATED_NETWORK_IDS=()
}

teardown() {
  local id
  for id in "${CREATED_INSTANCE_IDS[@]}"; do
    beanstack instance delete "$id" --force >/dev/null 2>&1 || true
  done
  for id in "${CREATED_NETWORK_IDS[@]}"; do
    beanstack network delete "$id" >/dev/null 2>&1 || true
  done
}

agent_network_nameservers() {
  local network_id="$1"
  beanstack cluster node sql "$NODE_ID" --query "select dns_nameservers from networks where id = '$network_id'" -o json | jq -r '.[0].dns_nameservers // ""'
}

agent_network_config_version() {
  local network_id="$1"
  beanstack cluster node sql "$NODE_ID" --query "select config_version from networks where id = '$network_id'" -o json | jq -r '.[0].config_version // ""'
}

wait_for_agent_nameserver() {
  local network_id="$1" want="$2" timeout="${3:-60}"
  local waited=0 current

  while true; do
    current=$(agent_network_nameservers "$network_id")
    if [[ "$current" == *"$want"* ]]; then
      return 0
    fi

    if (( waited >= timeout )); then
      echo "timed out waiting for nameserver '$want' on the agent row (last seen: '$current')" >&2
      return 1
    fi

    sleep 2
    waited=$((waited + 2))
  done
}

# bats test_tags=parallel
@test "a dead-end failed instance does not block dns convergence" {
  run beanstack network create --name "$(unique_name it-dns-deadend)" \
    --subnet 10.231.0.0/24 --dns-nameservers 198.51.100.53 -o json
  assert_success
  remember_network_from_output "$output"

  local id
  id=$(echo "kind: container
name: $(unique_name it-dns-deadend)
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
      - \"3600\"
    cwd: /
    terminal: false
    noNewPrivileges: true" | beanstack instance create --spec-file - -o json | jq -r '.id')
  [ -n "$id" ]
  CREATED_INSTANCE_IDS+=("$id")

  run beanstack network modify "$NETWORK_ID" --dns-nameservers 192.0.2.7
  assert_success

  wait_for_network_status "$NETWORK_ID" ready 60
}

@test "the placement push repairs a stale agent network row" {
  run beanstack network create --name "$(unique_name it-dns-race)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --subnet 10.232.0.0/24 --dns-nameservers 198.51.100.53 -o json
  assert_success
  remember_network_from_output "$output"

  local first
  first=$(create_instance_from_spec "$(container_spec_yaml "$(unique_name it-dns-race)" "$FIXTURE_IMAGE_NAME" "$NETWORK_ID")" | jq -r '.id')
  [ -n "$first" ]
  CREATED_INSTANCE_IDS+=("$first")

  run beanstack network modify "$NETWORK_ID" --dns-nameservers 192.0.2.7
  assert_success
  wait_for_network_status "$NETWORK_ID" ready 60

  run beanstack cluster node sql "$NODE_ID" --query "update networks set dns_nameservers = '[\"192.0.2.99\"]', config_version = 1 where id = '$NETWORK_ID'"
  assert_success
  assert_equal "$(agent_network_nameservers "$NETWORK_ID")" '["192.0.2.99"]'

  local second
  second=$(create_instance_from_spec "$(container_spec_yaml "$(unique_name it-dns-race2)" "$FIXTURE_IMAGE_NAME" "$NETWORK_ID")" | jq -r '.id')
  [ -n "$second" ]
  CREATED_INSTANCE_IDS+=("$second")

  wait_for_agent_nameserver "$NETWORK_ID" "192.0.2.7"
  assert_equal "$(network_field "$NETWORK_ID" status)" "ready"
}

# bats test_tags=parallel
@test "the version guard rejects an older config push" {
  run beanstack network create --name "$(unique_name it-dns-guard)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --subnet 10.233.0.0/24 --dns-nameservers 198.51.100.53 -o json
  assert_success
  remember_network_from_output "$output"

  local id
  id=$(create_instance_from_spec "$(container_spec_yaml "$(unique_name it-dns-guard)" "$FIXTURE_IMAGE_NAME" "$NETWORK_ID")" | jq -r '.id')
  [ -n "$id" ]
  CREATED_INSTANCE_IDS+=("$id")

  run beanstack cluster node sql "$NODE_ID" --query "update networks set dns_nameservers = '[\"192.0.2.88\"]', config_version = 999999 where id = '$NETWORK_ID'"
  assert_success

  run beanstack network modify "$NETWORK_ID" --dns-nameservers 192.0.2.7
  assert_success
  wait_for_network_status "$NETWORK_ID" ready 60

  assert_equal "$(agent_network_nameservers "$NETWORK_ID")" '["192.0.2.88"]'
  assert_equal "$(agent_network_config_version "$NETWORK_ID")" "999999"
}
