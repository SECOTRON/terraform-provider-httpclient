terraform {
  required_providers {
    httpclient = {
      source  = "secotron/httpclient"
      version = "~> 0.1"
    }
  }
}

# Configure one provider alias for each API.
provider "httpclient" {
  base_url = "https://api.example.com/v1"
  auth     = { bearer_token = var.token }
}

variable "token" {
  type      = string
  ephemeral = true
}
