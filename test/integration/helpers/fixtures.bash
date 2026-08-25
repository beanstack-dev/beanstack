IT_FIXTURE_IMAGE_NAME="it-fixture-debian-bookworm"
IT_FIXTURE_IMAGE_URL="https://cloud.debian.org/images/cloud/bookworm/latest/debian-12-genericcloud-amd64.qcow2"

ensure_fixture_image() {
  local found
  found=$(beanstack image list -o json | jq -r --arg name "$IT_FIXTURE_IMAGE_NAME" '[.images[]? | select(.name == $name)] | length')

  if [[ "$found" -eq 0 ]]; then
    beanstack image import vm "$IT_FIXTURE_IMAGE_URL" --name "$IT_FIXTURE_IMAGE_NAME" --quiet -o json >&2
  fi

  printf '%s' "$IT_FIXTURE_IMAGE_NAME"
}
