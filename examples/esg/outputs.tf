output "esg_id" {
  description = "Composite identity of the managed ESG."
  value       = mso_esg.example.id
}

output "vrf_reference" {
  description = "Resolved VRF reference read from the ESG."
  value       = data.mso_esg.example.vrf
}

output "annotations" {
  description = "All ESG annotations read from the ESG."
  value       = data.mso_esg.example.annotations
}

output "contracts" {
  description = "The contract relationships read from the ESG."
  value       = data.mso_esg.example.contracts
}

output "intra_esg_contracts" {
  description = "The intra-ESG contracts read from the ESG."
  value       = data.mso_esg.example.intra_esg_contracts
}

output "epg_selectors" {
  description = "All EPG selectors read from the ESG."
  value       = data.mso_esg.example.epg_selectors
}

output "external_epg_selectors" {
  description = "All external EPG selectors read from the ESG."
  value       = data.mso_esg.example.external_epg_selectors
}

output "subnet_selectors" {
  description = "Subnet selectors observed on the ESG."
  value       = data.mso_esg.example.subnet_selectors
}

output "external_subnet_selectors" {
  description = "External subnet selectors observed on the ESG."
  value       = data.mso_esg.example.external_subnet_selectors
}

output "tag_selectors" {
  description = "All tag selectors read from the ESG."
  value       = data.mso_esg.example.tag_selectors
}
