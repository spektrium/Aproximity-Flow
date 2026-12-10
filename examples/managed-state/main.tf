terraform {
  backend "http" {}
}

resource "terraform_data" "proof" {
  input = "Flow managed state"
}

output "proof" {
  value = terraform_data.proof.output
}
