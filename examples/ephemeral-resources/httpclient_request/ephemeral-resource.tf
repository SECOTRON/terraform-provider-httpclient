# Fetches a token that is never stored, and uses it for another provider alias.
provider "httpclient" {
  alias    = "login"
  base_url = "https://login.example.com"
}

ephemeral "httpclient_request" "token" {
  provider = httpclient.login
  method   = "POST"
  path     = "/session"
  body     = { client = "terraform", key = var.client_key }
  select   = "token"

  close = { path = "/session", headers = { Authorization = "Bearer {captured.output}" } }
}

provider "httpclient" {
  base_url = "https://api.example.com"
  auth     = { bearer_token = ephemeral.httpclient_request.token.output }
}

variable "client_key" {
  type      = string
  ephemeral = true
}
