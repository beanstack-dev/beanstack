terraform {
  required_providers {
    beanstack = {
      source  = "local/beanstack"
    }
  }
}

provider "beanstack" {
  endpoint = "localhost:50051"
}

resource "beanstack_network" "test" {
  name = "tf-test-network"
}
