volume_field() {
  local id="$1" field="$2"
  beanstack volume inspect "$id" -o json 2>/dev/null | jq -r ".${field}"
}

volume_count() {
  local id="$1"
  beanstack volume list -o json | jq -r --arg id "$id" '[.volumes[] | select(.id == $id)] | length'
}

wait_for_volume_gone() {
  local id="$1" timeout="${2:-30}"
  local waited=0

  while true; do
    if [[ "$(volume_count "$id")" == "0" ]]; then
      return 0
    fi

    if (( waited >= timeout )); then
      echo "timed out waiting for volume $id to be deleted (status: '$(volume_field "$id" status)', error: '$(volume_field "$id" statusError)')" >&2
      return 1
    fi

    sleep 1
    waited=$((waited + 1))
  done
}

delete_volume_and_wait() {
  local id="$1"
  beanstack volume delete "$id" >/dev/null 2>&1 || true
  wait_for_volume_gone "$id" 60 >/dev/null 2>&1 || true
}
