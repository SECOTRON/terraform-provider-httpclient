# A plain REST object. The API returns its ID when the object is created.
resource "httpclient_object" "project" {
  body = {
    name        = "Website"
    description = "Managed by Terraform"
    members = [
      { user = "ann", role = "owner" },
      { user = "bob", role = "viewer" },
    ]
  }

  list_keys  = { members = "user" } # the order of members does not matter
  replace_on = ["name"]             # this API cannot rename a project
  capture    = { id = "created.id" }

  create = { path = "/projects" }
  read   = { path = "/projects/{captured.id}" }
  update = { method = "PATCH", path = "/projects/{captured.id}" }
  delete = { path = "/projects/{captured.id}" }
}
