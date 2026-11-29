output "id" {
  value = cosmo_subgraph.test.id
}

output "name" {
  value = cosmo_subgraph.test.name
}

# Use the target ID (not the ID) to limit a cosmo_organization_group role to this subgraph.
output "target_id" {
  value = cosmo_subgraph.test.target_id
}
