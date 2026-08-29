load 'helpers/setup'
load 'helpers/beanstack'

setup() {
  PROJECT=$(unique_name itc)
  COMPOSE_FILE="$BATS_TEST_TMPDIR/compose.yml"
}

teardown() {
  beanstack compose down -f "$COMPOSE_FILE" -p "$PROJECT" >/dev/null 2>&1 || true
}

write_compose_file() {
  cat > "$COMPOSE_FILE" <<'EOF'
services:
  web:
    image: alpine
    command: ["/bin/sh", "-c", "test \"$FOO\" = bar && sleep 3600"]
    environment:
      FOO: bar
    depends_on:
      - db
  db:
    image: alpine
    command: ["sleep", "3600"]
EOF
}

instance_state() {
  beanstack instance status "$1" -o json 2>/dev/null | jq -r '.currentState'
}

wait_for_state() {
  local name="$1" want="$2" waited=0
  while [[ "$(instance_state "$name")" != "$want" ]]; do
    if (( waited >= 90 )); then
      echo "timed out waiting for $name to reach $want" >&2
      return 1
    fi
    sleep 2
    waited=$((waited + 2))
  done
}

@test "compose up starts services, ps sees them, down removes them" {
  write_compose_file

  run beanstack compose up -f "$COMPOSE_FILE" -p "$PROJECT"
  assert_success
  assert_output --partial "creating network ${PROJECT}-default"
  assert_output --partial "project ${PROJECT} is up"

  wait_for_state "${PROJECT}-web" "Running"
  wait_for_state "${PROJECT}-db" "Running"

  run beanstack compose ps -f "$COMPOSE_FILE" -p "$PROJECT" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.services | length')" "2"
  assert_equal "$(echo "$output" | jq -r '.services[] | select(.service == "web") | .state')" "Running"

  run beanstack instance inspect "${PROJECT}-web" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.networks[0].aliases[0]')" "web"

  run beanstack compose up -f "$COMPOSE_FILE" -p "$PROJECT"
  assert_success
  assert_output --partial "already exists"

  run beanstack compose down -f "$COMPOSE_FILE" -p "$PROJECT"
  assert_success
  assert_output --partial "project ${PROJECT} is down"

  run beanstack compose ps -f "$COMPOSE_FILE" -p "$PROJECT" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.services[] | select(.service == "web") | .state')" "absent"

  run beanstack network list -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r --arg n "${PROJECT}-default" '[.networks[] | select(.name == $n)] | length')" "0"
}

@test "unsupported compose keys warn instead of failing" {
  cat > "$COMPOSE_FILE" <<'EOF'
services:
  web:
    image: alpine
    command: ["sleep", "30"]
    ports:
      - "8080:80"
EOF

  run beanstack compose up -f "$COMPOSE_FILE" -p "$PROJECT"
  assert_success
  assert_output --partial "services.web.ports"
}

@test "a bind mount is rejected loudly" {
  cat > "$COMPOSE_FILE" <<'EOF'
services:
  web:
    image: alpine
    volumes:
      - ./data:/data
EOF

  run beanstack compose up -f "$COMPOSE_FILE" -p "$PROJECT"
  assert_failure
  assert_output --partial "bind mount"
}
