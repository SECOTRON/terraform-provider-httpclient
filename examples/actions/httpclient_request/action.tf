action "httpclient_request" "purge_cache" {
  config {
    path = "/cache/purge"
    body = { scope = "all" }
  }
}

resource "terraform_data" "release" {
  input = "v1"

  lifecycle {
    action_trigger {
      events  = [after_create, after_update]
      actions = [action.httpclient_request.purge_cache]
    }
  }
}
