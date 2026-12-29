data "httpclient_request" "regions" {
  path     = "/regions"
  select   = "items[].name"
  paginate = { next = "next" }
}

output "regions" {
  value = data.httpclient_request.regions.output
}
