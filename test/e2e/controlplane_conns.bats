load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/fixtures'

agent_connection_count() {
  ss -Htn state established '( dport = :4545 )' | wc -l
}

assert_bounded_growth() {
  local before="$1" after="$2" allowance="$3"
  if (( after > before + allowance )); then
    echo "control plane connections to the agent grew from $before to $after" >&2
    return 1
  fi
}

@test "node sql does not leak control plane connections to the agent" {
  local node before after
  node=$(beanstack cluster node list -o json | jq -r '.nodes[0].id')

  run beanstack cluster node sql "$node" --query "select 1"
  assert_success

  before=$(agent_connection_count)

  for _ in $(seq 1 20); do
    run beanstack cluster node sql "$node" --query "select 1"
    assert_success
  done

  after=$(agent_connection_count)
  assert_bounded_growth "$before" "$after" 5
}

@test "instance stop does not leak control plane connections to the agent" {
  local image name before after
  image=$(ensure_fixture_container_image)
  name=$(unique_name it-conns)

  NET_OUT=$(beanstack network create --name "$(unique_name it-conns)" --transport local --subnet 10.223.0.0/24 -o json)
  NETWORK_ID=$(echo "$NET_OUT" | jq -r '.id')

  INSTANCE_ID=$(cat <<SPEC | beanstack instance create --spec-file - --wait -o json | jq -r '.id'
kind: container
name: ${name}
arch: x86_64
image: ${image}
resources:
  cpu: 1
  memory: 256M
  disk: 1G
networks:
  - id: ${NETWORK_ID}
container:
  process:
    args: ["sleep", "3600"]
    cwd: /
    terminal: false
    noNewPrivileges: true
SPEC
)
  [ -n "$INSTANCE_ID" ]

  run beanstack instance stop "$INSTANCE_ID"
  assert_success

  before=$(agent_connection_count)

  for _ in $(seq 1 20); do
    run beanstack instance stop "$INSTANCE_ID"
    assert_success
  done

  after=$(agent_connection_count)
  assert_bounded_growth "$before" "$after" 5

  beanstack instance delete "$INSTANCE_ID" --force >/dev/null 2>&1 || true
  sleep 2
  beanstack network delete "$NETWORK_ID" >/dev/null 2>&1 || true
}
