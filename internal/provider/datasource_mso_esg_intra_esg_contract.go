package provider

import (
	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

func NewESGIntraESGContractDataSource() datasource.DataSource {
	return &esgContractDataSource{kind: models.ESGIntraESGContract, typeName: "esg_intra_esg_contract"}
}

func init() {
	registerDataSource("mso_esg_intra_esg_contract", NewESGIntraESGContractDataSource)
}
