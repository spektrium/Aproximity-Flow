terraform {
  required_providers {
    proxmox = {
      source = "bpg/proxmox"
    }
  }

  backend "s3" {}
}

provider "proxmox" {}

variable "node_name" {
  type = string
}

variable "template_vm_id" {
  type = number
}

variable "acceptance_vm_id" {
  type = number
}

variable "name" {
  type = string
}

resource "proxmox_virtual_environment_vm" "acceptance" {
  name      = var.name
  node_name = var.node_name
  vm_id     = var.acceptance_vm_id
  started   = true

  clone {
    vm_id = var.template_vm_id
    full  = true
  }

  agent {
    enabled = true
  }
}

output "vm_address" {
  description = "First non-loopback IPv4 reported by the guest agent."
  value = [
    for address in flatten(proxmox_virtual_environment_vm.acceptance.ipv4_addresses) :
    address if address != "127.0.0.1" && can(cidrnetmask("${address}/32"))
  ][0]
}
