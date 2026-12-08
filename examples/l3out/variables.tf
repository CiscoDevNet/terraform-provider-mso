variable "site_name" {
  description = "Name of an existing site in Nexus Dashboard Orchestration."
  type        = string
}

variable "node_group_bfd_key" {
  description = "Multi-hop BFD authentication key for the edge node group."
  type        = string
  sensitive   = true
}
