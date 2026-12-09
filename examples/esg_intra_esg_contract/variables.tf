variable "schema_id" {
  description = "The ID of the schema containing the ESG and contract."
  type        = string
}

variable "template_name" {
  description = "The name of the template containing the ESG and contract."
  type        = string
}

variable "anp_name" {
  description = "The name of the application network profile containing the ESG."
  type        = string
}

variable "esg_name" {
  description = "The name of the existing ESG."
  type        = string
}

variable "contract_name" {
  description = "The name of the existing contract."
  type        = string
}
