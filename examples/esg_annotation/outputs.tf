output "esg_annotation" {
  description = "The independently managed ESG annotation."
  value       = data.mso_esg_annotation.owner.value
}
