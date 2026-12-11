output "l3out_uuid" {
  value = mso_l3out.example.uuid
}

output "l3out_id" {
  value = mso_l3out.example.id
}

output "routed_interface_identity" {
  description = "Resolved identity of the optional routed interface."
  value = var.routed_interface == null ? null : {
    pod_id    = data.mso_l3out.example.nodes[var.routed_interface.node_key].pod_id
    node_id   = data.mso_l3out.example.nodes[var.routed_interface.node_key].node_id
    path      = data.mso_l3out.example.nodes[var.routed_interface.node_key].routed_interfaces[var.routed_interface.path].path
    path_type = data.mso_l3out.example.nodes[var.routed_interface.node_key].routed_interfaces[var.routed_interface.path].path_type
  }
}
