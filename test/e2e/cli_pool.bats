# bats file_tags=parallel

load 'helpers/setup'
load 'helpers/beanstack'

setup() {
  CREATED_POOL_IDS=()
}

teardown() {
  local id
  for id in "${CREATED_POOL_IDS[@]}"; do
    beanstack pool delete "$id" >/dev/null 2>&1 || true
  done
}

remember_pool_from_output() {
  POOL_ID=$(echo "$1" | jq -r '.id')
  CREATED_POOL_IDS+=("$POOL_ID")
}

pool_field() {
  local id="$1" field="$2"
  beanstack pool inspect "$id" -o json 2>/dev/null | jq -r ".${field}"
}

pool_count() {
  local id="$1"
  beanstack pool list -o json | jq -r --arg id "$id" '[.pools[] | select(.id == $id)] | length'
}

wait_for_pool_status() {
  local id="$1" want="$2" timeout="${3:-30}"
  local waited=0 status

  while true; do
    status=$(pool_field "$id" status)
    if [[ "$status" == "$want" ]]; then
      return 0
    fi

    if (( waited >= timeout )); then
      echo "timed out waiting for pool $id to reach status '$want' (last seen: '$status', error: '$(pool_field "$id" statusError)')" >&2
      return 1
    fi

    sleep 1
    waited=$((waited + 1))
  done
}

wait_for_pool_gone() {
  local id="$1" timeout="${2:-30}"
  local waited=0

  while true; do
    if [[ "$(pool_count "$id")" == "0" ]]; then
      return 0
    fi

    if (( waited >= timeout )); then
      echo "timed out waiting for pool $id to be deleted (status: '$(pool_field "$id" status)', error: '$(pool_field "$id" statusError)')" >&2
      return 1
    fi

    sleep 1
    waited=$((waited + 1))
  done
}

@test "creating a local pool works and becomes ready" {
  run beanstack pool create --name "$(unique_name it-pool)" --driver local -o json
  assert_success
  remember_pool_from_output "$output"

  assert_equal "$(pool_field "$POOL_ID" driver)" "local"
  assert_equal "$(pool_field "$POOL_ID" scope)" "nodelocal"
  wait_for_pool_status "$POOL_ID" ready
  assert_equal "$(pool_field "$POOL_ID" statusError)" "null"
}

@test "list reports the pool" {
  local name
  name=$(unique_name it-pool)

  run beanstack pool create --name "$name" --driver local -o json
  assert_success
  remember_pool_from_output "$output"
  wait_for_pool_status "$POOL_ID" ready

  run beanstack pool list -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r --arg id "$POOL_ID" '.pools[] | select(.id == $id) | .name')" "$name"
  assert_equal "$(echo "$output" | jq -r --arg id "$POOL_ID" '.pools[] | select(.id == $id) | .driver')" "local"
  assert_equal "$(echo "$output" | jq -r --arg id "$POOL_ID" '.pools[] | select(.id == $id) | .scope')" "nodelocal"
  assert_equal "$(echo "$output" | jq -r --arg id "$POOL_ID" '.pools[] | select(.id == $id) | .status')" "ready"
  assert_equal "$(echo "$output" | jq -r --arg id "$POOL_ID" '.pools[] | select(.id == $id) | .statusError')" "null"
}

@test "inspect reports the pool by name" {
  local name
  name=$(unique_name it-pool)

  run beanstack pool create --name "$name" --driver local -o json
  assert_success
  remember_pool_from_output "$output"
  wait_for_pool_status "$POOL_ID" ready

  run beanstack pool inspect "$name" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.id')" "$POOL_ID"
  assert_equal "$(echo "$output" | jq -r '.name')" "$name"
  assert_equal "$(echo "$output" | jq -r '.driver')" "local"
  assert_equal "$(echo "$output" | jq -r '.scope')" "nodelocal"
  assert_equal "$(echo "$output" | jq -r '.status')" "ready"
  assert_equal "$(echo "$output" | jq -r '.ceph')" "null"
}

@test "inspecting an unknown pool fails" {
  run beanstack pool inspect "$(unique_name it-pool-ghost)"
  assert_failure
}

@test "inspect without an identifier is a usage error" {
  run beanstack pool inspect
  assert_failure
  assert_output --partial "identifier is required"
}

@test "a deleted pool leaves the list" {
  run beanstack pool create --name "$(unique_name it-pool)" --driver local -o json
  assert_success
  remember_pool_from_output "$output"
  wait_for_pool_status "$POOL_ID" ready

  run beanstack pool delete "$POOL_ID"
  assert_success
  wait_for_pool_gone "$POOL_ID"

  run beanstack pool list -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r --arg id "$POOL_ID" '[.pools[] | select(.id == $id)] | length')" "0"
}

# bats test_tags=ceph
@test "an owned ceph pool creates its rbd pool and becomes ready" {
  local name
  name=$(unique_name it-pool)

  run beanstack pool create --name "$name" --driver ceph -o json
  assert_success
  remember_pool_from_output "$output"

  assert_equal "$(pool_field "$POOL_ID" driver)" "ceph"
  assert_equal "$(pool_field "$POOL_ID" ceph.pool)" "$name"
  assert_equal "$(pool_field "$POOL_ID" ceph.owned)" "true"
  wait_for_pool_status "$POOL_ID" ready 60
}

@test "a ceph pool with --ceph-pool uses the operator's rbd pool unowned" {
  run beanstack pool create --name "$(unique_name it-pool)" --driver ceph --ceph-pool existing-rbd -o json
  assert_success
  remember_pool_from_output "$output"

  assert_equal "$(pool_field "$POOL_ID" ceph.pool)" "existing-rbd"
  assert_equal "$(pool_field "$POOL_ID" ceph.owned)" "false"
  assert_equal "$(pool_field "$POOL_ID" scope)" "distributed"
  wait_for_pool_status "$POOL_ID" ready
}

@test "delete by id works" {
  run beanstack pool create --name "$(unique_name it-pool)" --driver local -o json
  assert_success
  remember_pool_from_output "$output"

  run beanstack pool delete "$POOL_ID"
  assert_success

  wait_for_pool_gone "$POOL_ID"
}

@test "delete by name works" {
  local name
  name=$(unique_name it-pool)

  run beanstack pool create --name "$name" --driver local -o json
  assert_success
  remember_pool_from_output "$output"

  run beanstack pool delete "$name"
  assert_success

  wait_for_pool_gone "$POOL_ID"
}

@test "deleting an unknown pool fails" {
  run beanstack pool delete "$(unique_name it-pool-ghost)"
  assert_failure
}

@test "delete without an identifier is a usage error" {
  run beanstack pool delete
  assert_failure
  assert_output --partial "identifier is required"
}

@test "a duplicate pool name is rejected" {
  local name
  name=$(unique_name it-pool)

  run beanstack pool create --name "$name" --driver local -o json
  assert_success
  remember_pool_from_output "$output"

  run beanstack pool create --name "$name" --driver local
  assert_failure
}

@test "--driver is required" {
  run beanstack pool create --name "$(unique_name it-pool)"
  assert_failure
}

@test "an unknown driver is rejected at parse time" {
  run beanstack pool create --name x --driver floppy
  assert_failure
  assert_output --partial "unknown driver"
}

@test "--ceph-pool with the local driver is rejected" {
  run beanstack pool create --name "$(unique_name it-pool)" --driver local --ceph-pool nope
  assert_failure
  assert_output --partial "only valid with --driver=ceph"
}
