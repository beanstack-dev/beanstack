terraform {
  required_providers {
    beanstack = {
      source  = "registry.terraform.io/raccooncloud/beanstack"
    }
  }
}


provider "beanstack" {
  endpoint = "localhost:4546"
}

# noinspection TfUnknownResource
# resource "beanstack_network" "test_net" {
#   name = "tf-test-network"
#   vlan_id = 1001
# }

# noinspection TfUnknownResource
# resource "beanstack_network" "test_net2" {
#   name = "tf-test-network2"
#   vlan_id = 1002
# }

# noinspection TfUnknownResource
# resource "beanstack_volume" "test_volume" {
#   name = "tf-test-volume"
#   size = "10GB"
# }

# noinspection TfUnknownResource
resource "beanstack_instance" "test_vm" {
  name = "tf-test-vm"
  type = "vm"
  arch = "x86_64"

  resources = {
    cpu    = 4
    memory = "4GiB"
    disk   = "10GB"
  }


  source = {
    url = "https://fastly.mirror.pkgbuild.com/images/v20260315.500742/Arch-Linux-x86_64-cloudimg.qcow2"
    digest = "74403af7ca9ec85766f0143d33b5b7a6717413a6a0fb9c276d403e21f057cd72"
  }

  vm = {
    cloud_init = {
      metadata = <<EOF
instance-id: d0db5509-05e1-4dc4-9863-4cd9fcf1cb31
EOF
      user_data = <<EOF
#cloud-config
users:
  - name: root
    lock_passwd: false
    hashed_passwd: "$6$rounds=4096$nqxzsCUB62RiUjKp$YX0V8FDfz/9LdV6d5s0UGKBT8tAH2svzBILoS9Z/rWXjcny9Z9.ANt5XI6PU87268UrJrWeqtmH1lupgZtKZI/"
    environment:
      TERM: xterm-256color
  - name: arch
    lock_passwd: false
    hashed_passwd: "$6$ekjadUze3yUXluSP$KTBA960c5FiFQIVHz7WQ8/9paorVjLWbnQ./NpUG8sE99ehX4SELqrMPEFq/yFKCB55i9gw6xbg.75i49WRlh/"
    environment:
      TERM: xterm-256color
runcmd:
  - echo 'PermitRootLogin yes' >> /etc/ssh/sshd_config
EOF
    }
  }

  # noinspection TfUnknownBlockType
  # network {
  #   id = beanstack_network.test_net.id
  # }

  # noinspection TfUnknownBlockType
  # network {
  #   id = beanstack_network.test_net2.id
  # }

  # noinspection TfUnknownBlockType
  # volume {
  #   id = beanstack_volume.test_volume.id
  # }
}
