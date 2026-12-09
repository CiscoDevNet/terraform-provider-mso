output "selector_id" {
  description = "Terraform identity of the ESG external subnet selector."
  value       = mso_esg_external_subnet_selector.example.id
}

output "selector_ip" {
  description = "IP address or CIDR read from the ESG external subnet selector."
  value       = data.mso_esg_external_subnet_selector.example.ip
}

output "shared" {
  description = "Whether the external subnet selector is shared."
  value       = data.mso_esg_external_subnet_selector.example.shared
}
