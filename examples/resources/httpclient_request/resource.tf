# Sent once, and again when triggers change.
resource "httpclient_request" "reindex" {
  path     = "/search/reindex"
  body     = { scope = "all" }
  select   = "job.id"
  triggers = { schema_version = 3 }

  poll = {
    path      = "/jobs/{captured.output}"
    until     = "state == 'done'"
    fail_when = "state == 'failed'"
  }
}
