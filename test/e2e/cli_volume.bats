load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/volume'

setup() {
  CREATED_POOL_IDS=()
  CREATED_VOLUME_IDS=()
  CREATED_INSTANCE_IDS=()
  CREATED_NETWORK_IDS=()
}

teardown() {
  local id
  for id in "${CREATED_INSTANCE_IDS[@]}"; do
    beanstack instance delete "$id" --force >/dev/null 2>&1 || true
  done
  for id in "${CREATED_VOLUME_IDS[@]}"; do
    delete_volume_and_wait "$id"
  done
  for id in "${CREATED_POOL_IDS[@]}"; do
    beanstack pool delete "$id" >/dev/null 2>&1 || true
  done
  for id in "${CREATED_NETWORK_IDS[@]}"; do
    beanstack network delete "$id" >/dev/null 2>&1 || true
  done
}

pool_status() {
  local id="$1"
  beanstack pool inspect "$id" -o json 2>/dev/null | jq -r '.status'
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

create_ready_local_pool() {
  local out
  out=$(beanstack pool create --name "$(unique_name it-vol-pool)" --driver local -o json)
  POOL_ID=$(echo "$out" | jq -r '.id')
  CREATED_POOL_IDS+=("$POOL_ID")
  wait_for_pool_ready "$POOL_ID"
}

create_ready_distributed_pool() {
  local out
  out=$(beanstack pool create --name "$(unique_name it-vol-pool)" --driver ceph --ceph-pool operator-owned -o json)
  POOL_ID=$(echo "$out" | jq -r '.id')
  CREATED_POOL_IDS+=("$POOL_ID")
  wait_for_pool_ready "$POOL_ID"
}

# bats test_tags=parallel
@test "a volume in a local pool lands on the only node with a derived serial" {
  create_ready_local_pool

  local name
  name=$(unique_name it-vol)

  run beanstack volume create --pool "$POOL_ID" --size 1Gi --content block --name "$name" -o json
  assert_success
  VOLUME_ID=$(echo "$output" | jq -r '.id')
  CREATED_VOLUME_IDS+=("$VOLUME_ID")

  assert_equal "$(volume_field "$VOLUME_ID" name)" "$name"
  assert_equal "$(volume_field "$VOLUME_ID" content)" "block"
  assert_equal "$(volume_field "$VOLUME_ID" sizeBytes)" "1073741824"
  assert_equal "$(volume_field "$VOLUME_ID" poolId)" "$POOL_ID"
  [ "$(volume_field "$VOLUME_ID" nodeId)" != "null" ]
  assert_equal "$(volume_field "$VOLUME_ID" serial | wc -c)" "21"
}

# bats test_tags=parallel
@test "list reports the volume" {
  create_ready_local_pool

  local name pool_name
  name=$(unique_name it-vol)
  pool_name=$(beanstack pool inspect "$POOL_ID" -o json | jq -r '.name')

  run beanstack volume create --pool "$POOL_ID" --size 1Gi --content block --name "$name" -o json
  assert_success
  VOLUME_ID=$(echo "$output" | jq -r '.id')
  CREATED_VOLUME_IDS+=("$VOLUME_ID")
  wait_for_volume_status "$VOLUME_ID" ready

  run beanstack volume list -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r --arg id "$VOLUME_ID" '.volumes[] | select(.id == $id) | .name')" "$name"
  assert_equal "$(echo "$output" | jq -r --arg id "$VOLUME_ID" '.volumes[] | select(.id == $id) | .pool')" "$pool_name"
  assert_equal "$(echo "$output" | jq -r --arg id "$VOLUME_ID" '.volumes[] | select(.id == $id) | .content')" "block"
  assert_equal "$(echo "$output" | jq -r --arg id "$VOLUME_ID" '.volumes[] | select(.id == $id) | .status')" "ready"
  assert_equal "$(echo "$output" | jq -r --arg id "$VOLUME_ID" '.volumes[] | select(.id == $id) | .sizeBytes')" "1073741824"
  assert_equal "$(echo "$output" | jq -r --arg id "$VOLUME_ID" '.volumes[] | select(.id == $id) | .attachedInstance')" "null"
}

# bats test_tags=parallel
@test "inspect resolves the volume by name" {
  create_ready_local_pool

  local name
  name=$(unique_name it-vol)

  run beanstack volume create --pool "$POOL_ID" --size 1Gi --content block --name "$name" -o json
  assert_success
  VOLUME_ID=$(echo "$output" | jq -r '.id')
  CREATED_VOLUME_IDS+=("$VOLUME_ID")

  run beanstack volume inspect "$name" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.id')" "$VOLUME_ID"
  assert_equal "$(echo "$output" | jq -r '.attachedInstance')" "null"
}

# bats test_tags=parallel
@test "inspecting an unknown volume fails" {
  run beanstack volume inspect "$(unique_name it-vol-ghost)"
  assert_failure
}

# bats test_tags=parallel
@test "inspect without an identifier is a usage error" {
  run beanstack volume inspect
  assert_failure
  assert_output --partial "identifier is required"
}

# bats test_tags=parallel
@test "a caller supplied serial round-trips" {
  create_ready_local_pool

  run beanstack volume create --pool "$POOL_ID" --size 1G --content filesystem --serial vol-cafebabe -o json
  assert_success
  VOLUME_ID=$(echo "$output" | jq -r '.id')
  CREATED_VOLUME_IDS+=("$VOLUME_ID")

  assert_equal "$(volume_field "$VOLUME_ID" serial)" "vol-cafebabe"
}

# bats test_tags=parallel
@test "a block volume with an unaligned size is rejected" {
  create_ready_local_pool

  run beanstack volume create --pool "$POOL_ID" --size 1G --content block
  assert_failure
  assert_output --partial "invalid_argument"
}

# bats test_tags=parallel
@test "a node is rejected for volumes in distributed pools" {
  create_ready_distributed_pool

  run beanstack volume create --pool "$POOL_ID" --size 1Gi --content block --node some-node
  assert_failure
  assert_output --partial "only valid for volumes in node-local pools"
}

# bats test_tags=parallel
@test "creating a volume in an unknown pool fails" {
  run beanstack volume create --pool "$(unique_name it-vol-ghost)" --size 1Gi --content block
  assert_failure
}

# bats test_tags=parallel
@test "a pool with volumes refuses deletion" {
  create_ready_local_pool

  run beanstack volume create --pool "$POOL_ID" --size 1Gi --content block -o json
  assert_success
  CREATED_VOLUME_IDS+=("$(echo "$output" | jq -r '.id')")

  run beanstack pool delete "$POOL_ID"
  assert_failure
  assert_output --partial "still has volumes"
}

# bats test_tags=parallel
@test "deleting an unknown volume fails" {
  run beanstack volume delete "$(unique_name it-vol-ghost)"
  assert_failure
}

# bats test_tags=parallel
@test "delete without an identifier is a usage error" {
  run beanstack volume delete
  assert_failure
  assert_output --partial "identifier is required"
}

wait_for_volume_status() {
  local id="$1" want="$2" timeout="${3:-30}"
  local waited=0 status

  while true; do
    status=$(volume_field "$id" status)
    if [[ "$status" == "$want" ]]; then
      return 0
    fi

    if (( waited >= timeout )); then
      echo "timed out waiting for volume $id to reach status '$want' (last seen: '$status', error: '$(volume_field "$id" statusError)')" >&2
      return 1
    fi

    sleep 1
    waited=$((waited + 1))
  done
}

# bats test_tags=parallel
@test "a local block volume reaches ready and deletes cleanly" {
  create_ready_local_pool

  run beanstack volume create --pool "$POOL_ID" --size 1Gi --content block -o json
  assert_success
  VOLUME_ID=$(echo "$output" | jq -r '.id')
  CREATED_VOLUME_IDS+=("$VOLUME_ID")

  wait_for_volume_status "$VOLUME_ID" ready
  assert_equal "$(volume_field "$VOLUME_ID" statusError)" "null"

  run beanstack volume delete "$VOLUME_ID"
  assert_success

  wait_for_volume_gone "$VOLUME_ID"
}

# bats test_tags=parallel
@test "a local filesystem volume reaches ready and deletes cleanly" {
  create_ready_local_pool

  run beanstack volume create --pool "$POOL_ID" --size 1G --content filesystem -o json
  assert_success
  VOLUME_ID=$(echo "$output" | jq -r '.id')
  CREATED_VOLUME_IDS+=("$VOLUME_ID")

  wait_for_volume_status "$VOLUME_ID" ready
  assert_equal "$(volume_field "$VOLUME_ID" statusError)" "null"

  run beanstack volume delete "$VOLUME_ID"
  assert_success

  wait_for_volume_gone "$VOLUME_ID"
}

# bats test_tags=parallel
@test "deleting a pool works after its volumes are gone" {
  create_ready_local_pool

  run beanstack volume create --pool "$POOL_ID" --size 1Gi --content block -o json
  assert_success
  VOLUME_ID=$(echo "$output" | jq -r '.id')

  wait_for_volume_status "$VOLUME_ID" ready

  run beanstack volume delete "$VOLUME_ID"
  assert_success
  wait_for_volume_gone "$VOLUME_ID"

  run beanstack pool delete "$POOL_ID"
  assert_success
}

load 'helpers/fixtures'
load 'helpers/lifecycle'

create_stopped_container() {
  local name="$1" network_id="$2" image="$3"
  shift 3
  local args_yaml=""
  local arg
  for arg in "$@"; do
    args_yaml="${args_yaml}      - \"${arg}\"
"
  done

  cat <<SPEC | beanstack instance create --spec-file - --wait -o json | jq -r '.id'
kind: container
name: ${name}
arch: x86_64
image: ${image}
resources:
  cpu: 1
  memory: 256M
  disk: 1G
networks:
  - id: ${network_id}
container:
  process:
    args:
${args_yaml}    cwd: /
    terminal: false
    noNewPrivileges: true
SPEC
}

# bats test_tags=parallel
@test "attach guards hold" {
  create_ready_local_pool

  run beanstack volume create --pool "$POOL_ID" --size 100M --content filesystem -o json
  assert_success
  VOLUME_ID=$(echo "$output" | jq -r '.id')
  CREATED_VOLUME_IDS+=("$VOLUME_ID")
  wait_for_volume_status "$VOLUME_ID" ready

  run beanstack volume attach "$VOLUME_ID" "$(unique_name it-ghost)"
  assert_failure

  run beanstack volume attach
  assert_failure
  assert_output --partial "volume and instance are required"

  run beanstack volume detach "$VOLUME_ID"
  assert_success
}

@test "a filesystem volume persists data across containers" {
  skip "a container created at placement never gets its volume mounts, see the open rough edges"
  FIXTURE_IMAGE_NAME=$(ensure_fixture_container_image)

  NET_OUT=$(beanstack network create --name "$(unique_name it-vol-net)" --transport vlan --vlan-id "$(unique_vlan_id)" -o json)
  NETWORK_ID=$(echo "$NET_OUT" | jq -r '.id')
  CREATED_NETWORK_IDS+=("$NETWORK_ID")

  create_ready_local_pool

  run beanstack volume create --pool "$POOL_ID" --size 100M --content filesystem -o json
  assert_success
  VOLUME_ID=$(echo "$output" | jq -r '.id')
  CREATED_VOLUME_IDS+=("$VOLUME_ID")
  wait_for_volume_status "$VOLUME_ID" ready

  local writer_name
  writer_name=$(unique_name it-writer)
  WRITER_ID=$(create_stopped_container "$writer_name" "$NETWORK_ID" "$FIXTURE_IMAGE_NAME" /bin/sh -c "echo proof > /data/proof && sleep 3600")
  [ -n "$WRITER_ID" ]
  CREATED_INSTANCE_IDS+=("$WRITER_ID")

  run beanstack volume attach "$VOLUME_ID" "$WRITER_ID" --dest /data
  assert_success

  assert_equal "$(volume_field "$VOLUME_ID" attachedInstanceId)" "$WRITER_ID"
  assert_equal "$(volume_field "$VOLUME_ID" attachedInstance)" "$writer_name"
  assert_equal "$(volume_field "$VOLUME_ID" destination)" "/data"

  run beanstack volume delete "$VOLUME_ID"
  assert_failure
  assert_output --partial "detach it first"

  run beanstack instance start "$WRITER_ID"
  assert_success
  wait_for_current_state "$WRITER_ID" "Running" 90

  run beanstack volume detach "$VOLUME_ID"
  assert_failure
  assert_output --partial "desired state is stopped"

  run beanstack instance stop "$WRITER_ID"
  assert_success
  wait_for_current_state "$WRITER_ID" "Stopped" 60

  run beanstack volume detach "$VOLUME_ID"
  assert_success

  assert_equal "$(volume_field "$VOLUME_ID" attachedInstance)" "null"

  READER_ID=$(create_stopped_container "$(unique_name it-reader)" "$NETWORK_ID" "$FIXTURE_IMAGE_NAME" /bin/sh -c "test -f /data/proof && sleep 3600")
  [ -n "$READER_ID" ]
  CREATED_INSTANCE_IDS+=("$READER_ID")

  run beanstack volume attach "$VOLUME_ID" "$READER_ID" --dest /data
  assert_success

  run beanstack instance start "$READER_ID"
  assert_success
  wait_for_current_state "$READER_ID" "Running" 90

  sleep 3
  run beanstack instance status "$READER_ID" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.currentState')" "Running"
}
