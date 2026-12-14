terraform {
  backend "http" {}
}

resource "terraform_data" "proof" {
  input = "west"
}

output "proof" {
  value = terraform_data.proof.output
}
