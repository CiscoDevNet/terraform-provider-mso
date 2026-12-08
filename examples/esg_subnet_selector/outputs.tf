output "selector_id" {
  description = "Terraform identity of the ESG subnet selector."
  value       = mso_esg_subnet_selector.example.id
}

output "selector_ip" {
  description = "IP address or CIDR read from the ESG subnet selector."
  value       = data.mso_esg_subnet_selector.example.ip
}
