load 'helpers/setup'
load 'helpers/beanstack'

setup() {
  CREATED_POOL_IDS=()
  CREATED_VOLUME_IDS=()
}

teardown() {
  local id
  for id in "${CREATED_VOLUME_IDS[@]}"; do
    beanstack volume delete "$id" >/dev/null 2>&1 || true
  done
  for id in "${CREATED_POOL_IDS[@]}"; do
    beanstack pool delete "$id" >/dev/null 2>&1 || true
  done
}

volume_row() {
  local id="$1" column="$2"
  beanstack cluster sql --query "select ${column} from volumes where id = '${id}'" -o json | jq -r ".[0].${column}"
}

pool_status() {
  local id="$1"
  beanstack cluster sql --query "select status from pools where id = '${id}'" -o json | jq -r '.[0].status'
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

@test "a volume in a local pool lands on the only node with a derived serial" {
  create_ready_local_pool

  local name
  name=$(unique_name it-vol)

  run beanstack volume create --pool "$POOL_ID" --size 1G --content block --name "$name" -o json
  assert_success
  VOLUME_ID=$(echo "$output" | jq -r '.id')
  CREATED_VOLUME_IDS+=("$VOLUME_ID")

  assert_equal "$(volume_row "$VOLUME_ID" name)" "$name"
  assert_equal "$(volume_row "$VOLUME_ID" content)" "block"
  assert_equal "$(volume_row "$VOLUME_ID" size_bytes)" "1000000000"
  assert_equal "$(volume_row "$VOLUME_ID" pool_id)" "$POOL_ID"
  [ "$(volume_row "$VOLUME_ID" node_id)" != "null" ]
  assert_equal "$(volume_row "$VOLUME_ID" serial | wc -c)" "21"
}

@test "a caller supplied serial round-trips" {
  create_ready_local_pool

  run beanstack volume create --pool "$POOL_ID" --size 1G --content filesystem --serial vol-cafebabe -o json
  assert_success
  VOLUME_ID=$(echo "$output" | jq -r '.id')
  CREATED_VOLUME_IDS+=("$VOLUME_ID")

  assert_equal "$(volume_row "$VOLUME_ID" serial)" "vol-cafebabe"
}

@test "a node is rejected for volumes in distributed pools" {
  create_ready_distributed_pool

  run beanstack volume create --pool "$POOL_ID" --size 1G --content block --node some-node
  assert_failure
  assert_output --partial "only valid for nodelocal pools"
}

@test "creating a volume in an unknown pool fails" {
  run beanstack volume create --pool "$(unique_name it-vol-ghost)" --size 1G --content block
  assert_failure
}

@test "a pool with volumes refuses deletion" {
  create_ready_local_pool

  run beanstack volume create --pool "$POOL_ID" --size 1G --content block -o json
  assert_success
  CREATED_VOLUME_IDS+=("$(echo "$output" | jq -r '.id')")

  run beanstack pool delete "$POOL_ID"
  assert_failure
  assert_output --partial "still has volumes"
}

@test "deleting an unknown volume fails" {
  run beanstack volume delete "$(unique_name it-vol-ghost)"
  assert_failure
}

@test "delete without an identifier is a usage error" {
  run beanstack volume delete
  assert_failure
  assert_output --partial "identifier is required"
}

@test "a local volume records that the agent storage service is missing" {
  create_ready_local_pool

  run beanstack volume create --pool "$POOL_ID" --size 1G --content block -o json
  assert_success
  VOLUME_ID=$(echo "$output" | jq -r '.id')
  CREATED_VOLUME_IDS+=("$VOLUME_ID")

  local waited=0
  while [[ "$(volume_row "$VOLUME_ID" status_error)" == "null" ]]; do
    if (( waited >= 15 )); then
      echo "timed out waiting for volume $VOLUME_ID status_error" >&2
      return 1
    fi
    sleep 1
    waited=$((waited + 1))
  done

  assert_equal "$(volume_row "$VOLUME_ID" status)" "pending"
  run volume_row "$VOLUME_ID" status_error
  assert_output --partial "agent storage service"
}
