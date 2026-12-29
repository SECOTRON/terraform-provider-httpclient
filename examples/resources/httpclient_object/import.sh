# The import ID is a JSON document: how to read the object, which fields to
# manage (their values may be null), and the captured values the requests need.
terraform import httpclient_object.project '{
  "read": {"path": "/projects/{captured.id}"},
  "body": {"name": null, "description": null, "members": [{"user": null, "role": null}]},
  "captured": {"id": "42"}
}'
