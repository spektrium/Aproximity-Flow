terraform {
  backend "http" {}
}

resource "terraform_data" "proof" {
  input = "east"
}

output "proof" {
  value = terraform_data.proof.output
}
