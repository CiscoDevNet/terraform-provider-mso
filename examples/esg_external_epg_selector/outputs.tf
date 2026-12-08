output "selector_id" {
  description = "Composite identity of the selector."
  value       = mso_esg_external_epg_selector.example.id
}

output "referenced_epg" {
  description = "Resolved reference read from the selector."
  value       = data.mso_esg_external_epg_selector.example.external_epg
}
