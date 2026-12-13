# bats file_tags=parallel

load 'helpers/setup'
load 'helpers/beanstack'

setup() {
  export XDG_CONFIG_HOME="$BATS_TEST_TMPDIR/xdg"
}

@test "adding a profile and selecting it makes it current" {
  run beanstack profile add p1 --endpoint localhost:1234
  assert_success

  run beanstack profile use p1
  assert_success

  run beanstack profile current -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.name')" "p1"
  assert_equal "$(echo "$output" | jq -r '.endpoint')" "localhost:1234"
}

@test "add strips the tcp scheme from the endpoint" {
  run beanstack profile add p1 --endpoint tcp://somehost:4546
  assert_success

  run beanstack profile list -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.profiles[0].endpoint')" "somehost:4546"
}

@test "adding a duplicate profile fails without --force and succeeds with it" {
  beanstack profile add p1 --endpoint localhost:1

  run beanstack profile add p1 --endpoint localhost:2
  assert_failure
  assert_output --partial "already exists"

  run beanstack profile add p1 --endpoint localhost:2 --force
  assert_success

  run beanstack profile list -o json
  assert_equal "$(echo "$output" | jq -r '.profiles[0].endpoint')" "localhost:2"
}

@test "current without any profile fails with guidance" {
  run beanstack profile current
  assert_failure
  assert_output --partial "no profile configured"
}

@test "the global --profile flag rejects an unknown profile with guidance" {
  beanstack profile add p1 --endpoint localhost:1
  beanstack profile use p1

  run beanstack --profile ghost profile current
  assert_failure
  assert_output --partial "not found"
}

@test "edit updates the endpoint and strips the scheme" {
  beanstack profile add p1 --endpoint localhost:1

  run beanstack profile edit p1 --endpoint tcp://otherhost:2
  assert_success

  run beanstack profile list -o json
  assert_equal "$(echo "$output" | jq -r '.profiles[0].endpoint')" "otherhost:2"
}

@test "edit without --endpoint is a usage error" {
  beanstack profile add p1 --endpoint localhost:1

  run beanstack profile edit p1
  assert_failure
  assert_output --partial "nothing to edit"
}

@test "editing an unknown profile fails" {
  run beanstack profile edit ghost --endpoint localhost:1
  assert_failure
  assert_output --partial "not found"
}

@test "rename moves a profile and refuses to overwrite another" {
  beanstack profile add a --endpoint localhost:1
  beanstack profile add b --endpoint localhost:2

  run beanstack profile rename a c
  assert_success

  run beanstack profile list -o json
  assert_equal "$(echo "$output" | jq -r '[.profiles[].name] | sort | join(",")')" "b,c"

  run beanstack profile rename c b
  assert_failure
  assert_output --partial "already exists"
}

@test "renaming a profile to its own name is a no-op" {
  beanstack profile add a --endpoint localhost:1

  run beanstack profile rename a a
  assert_success

  run beanstack profile list -o json
  assert_equal "$(echo "$output" | jq -r '.profiles | length')" "1"
}

@test "remove deletes a profile and is idempotent" {
  beanstack profile add p1 --endpoint localhost:1

  run beanstack profile remove p1
  assert_success

  run beanstack profile remove p1
  assert_success

  run beanstack profile list -o json
  assert_equal "$(echo "$output" | jq -r '.profiles | length')" "0"
}

@test "profile list is sorted by name" {
  beanstack profile add zeta --endpoint localhost:1
  beanstack profile add alpha --endpoint localhost:2

  run beanstack profile list -o json
  assert_equal "$(echo "$output" | jq -r '[.profiles[].name] | join(",")')" "alpha,zeta"
}

@test "using an unknown profile fails" {
  run beanstack profile use ghost
  assert_failure
  assert_output --partial "not found"
}
