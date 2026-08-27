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

pool_row() {
  local id="$1" column="$2"
  beanstack cluster sql --query "select ${column} from pools where id = '${id}'" -o json | jq -r ".[0].${column}"
}

@test "creating a local pool works" {
  run beanstack pool create --name "$(unique_name it-pool)" --driver local -o json
  assert_success
  remember_pool_from_output "$output"

  assert_equal "$(pool_row "$POOL_ID" driver)" "local"
}

# bats test_tags=ceph
@test "a ceph pool without --ceph-pool is owned and named after the pool" {
  local name
  name=$(unique_name it-pool)

  run beanstack pool create --name "$name" --driver ceph -o json
  assert_success
  remember_pool_from_output "$output"

  assert_equal "$(pool_row "$POOL_ID" driver)" "ceph"
  assert_equal "$(pool_row "$POOL_ID" details | jq -r '.pool')" "$name"
  assert_equal "$(pool_row "$POOL_ID" details | jq -r '.owned')" "true"
}

# bats test_tags=ceph
@test "a ceph pool with --ceph-pool uses the operator's rbd pool unowned" {
  run beanstack pool create --name "$(unique_name it-pool)" --driver ceph --ceph-pool existing-rbd -o json
  assert_success
  remember_pool_from_output "$output"

  assert_equal "$(pool_row "$POOL_ID" details | jq -r '.pool')" "existing-rbd"
  assert_equal "$(pool_row "$POOL_ID" details | jq -r '.owned')" "false"
}

@test "delete by id works" {
  run beanstack pool create --name "$(unique_name it-pool)" --driver local -o json
  assert_success
  remember_pool_from_output "$output"

  run beanstack pool delete "$POOL_ID"
  assert_success

  assert_equal "$(pool_row "$POOL_ID" driver)" "null"
}

@test "delete by name works" {
  local name
  name=$(unique_name it-pool)

  run beanstack pool create --name "$name" --driver local -o json
  assert_success
  remember_pool_from_output "$output"

  run beanstack pool delete "$name"
  assert_success

  assert_equal "$(pool_row "$POOL_ID" driver)" "null"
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
