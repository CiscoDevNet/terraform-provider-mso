package provider

import (
	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func NewESGIntraESGContractResource() resource.Resource {
	return &esgContractResource{kind: models.ESGIntraESGContract, typeName: "esg_intra_esg_contract"}
}

func init() {
	registerResource("mso_esg_intra_esg_contract", NewESGIntraESGContractResource)
}
