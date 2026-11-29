resource "cosmo_namespace" "team" {
  name = var.namespace
}

# A group whose members can view the whole organization and administer one namespace.
resource "cosmo_organization_group" "team" {
  name        = var.name
  description = "Platform team"

  rules = [
    { role = "organization-viewer" },
    { role = "namespace-admin", namespaces = [cosmo_namespace.team.id] },
  ]

  # Needed only if people or API keys outside Terraform are still in the group when it is destroyed.
  # move_members_to_group_id = data.cosmo_organization_group.viewer.id
}

data "cosmo_subgraph" "products" {
  name      = "products"
  namespace = cosmo_namespace.team.name
}

# A group for a CI pipeline's API key: it can publish and check the schema of one subgraph, and
# approve failed checks for it. Roles limited with `resources` take the subgraph's target_id, not
# its id. They don't allow creating or deleting subgraphs: that needs `subgraph-admin` for the
# whole namespace (or for all namespaces).
resource "cosmo_organization_group" "products_ci" {
  name = "products-ci"

  rules = [
    { role = "subgraph-publisher", resources = [data.cosmo_subgraph.products.target_id] },
    { role = "subgraph-check-approver", resources = [data.cosmo_subgraph.products.target_id] },
  ]
}
