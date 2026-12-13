# bats file_tags=parallel

load 'helpers/setup'
load 'helpers/beanstack'

setup() {
  TEST_IMAGE_NAME=$(unique_name it-cli-img)
  TEST_IMAGE_FILE="$BATS_TEST_TMPDIR/payload.img"
  head -c 1048576 /dev/urandom > "$TEST_IMAGE_FILE"
  TEST_IMAGE_SHA256=$(sha256sum "$TEST_IMAGE_FILE" | cut -d' ' -f1)
}

teardown() {
  beanstack image delete "$TEST_IMAGE_NAME" >/dev/null 2>&1 || true
}

image_field() {
  local name="$1" field="$2"
  beanstack image list -o json | jq -r --arg name "$name" ".images[] | select(.name == \$name) | .${field}"
}

@test "uploading an image from a file round-trips through list" {
  run beanstack image import kernel "$TEST_IMAGE_FILE" --name "$TEST_IMAGE_NAME" --quiet -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.sha256')" "$TEST_IMAGE_SHA256"

  assert_equal "$(image_field "$TEST_IMAGE_NAME" type)" "kernel"
  assert_equal "$(image_field "$TEST_IMAGE_NAME" sha256)" "$TEST_IMAGE_SHA256"
  assert_equal "$(image_field "$TEST_IMAGE_NAME" size)" "1048576"
}

@test "an uploaded kernel records image init mode" {
  run beanstack image import kernel "$TEST_IMAGE_FILE" --name "$TEST_IMAGE_NAME" --quiet -o json
  assert_success

  assert_equal "$(image_field "$TEST_IMAGE_NAME" initMode)" "image"
}

@test "an uploaded rootfs defaults to image init mode" {
  run beanstack image import rootfs "$TEST_IMAGE_FILE" --name "$TEST_IMAGE_NAME" --quiet -o json
  assert_success

  assert_equal "$(image_field "$TEST_IMAGE_NAME" initMode)" "image"
}

@test "--init-mode beanstack on a rootfs is recorded" {
  run beanstack image import rootfs "$TEST_IMAGE_FILE" --name "$TEST_IMAGE_NAME" --quiet --init-mode beanstack -o json
  assert_success

  assert_equal "$(image_field "$TEST_IMAGE_NAME" initMode)" "beanstack"
}

@test "--init-mode on a non-rootfs image is rejected" {
  run beanstack image import kernel "$TEST_IMAGE_FILE" --name "$TEST_IMAGE_NAME" --quiet --init-mode beanstack
  assert_failure
  assert_output --partial "only applies to rootfs images"
}

@test "an unknown --init-mode is rejected" {
  run beanstack image import rootfs "$TEST_IMAGE_FILE" --name "$TEST_IMAGE_NAME" --quiet --init-mode nonsense
  assert_failure
  assert_output --partial "expected image or beanstack"
}

@test "delete by name removes the image from list" {
  run beanstack image import kernel "$TEST_IMAGE_FILE" --name "$TEST_IMAGE_NAME" --quiet -o json
  assert_success

  run beanstack image delete "$TEST_IMAGE_NAME"
  assert_success

  assert_equal "$(image_field "$TEST_IMAGE_NAME" sha256)" ""
}

@test "an upload with a wrong --sha256 is rejected" {
  run beanstack image import kernel "$TEST_IMAGE_FILE" --name "$TEST_IMAGE_NAME" --quiet \
    --sha256 0000000000000000000000000000000000000000000000000000000000000000 -o json
  assert_failure
}

@test "an unknown image type is a usage error" {
  run beanstack image import floppy "$TEST_IMAGE_FILE"
  assert_failure
  assert_output --partial "vm, rootfs, kernel, oci"
}

@test "importing a missing file fails" {
  run beanstack image import kernel "$BATS_TEST_TMPDIR/does-not-exist"
  assert_failure
}

@test "import without a source is a usage error" {
  run beanstack image import kernel
  assert_failure
  assert_output --partial "source is required"
}

@test "deleting an unknown image fails" {
  run beanstack image delete "$(unique_name it-cli-ghost)"
  assert_failure
}
