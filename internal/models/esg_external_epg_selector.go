package models

import "github.com/hashicorp/terraform-plugin-framework/types"

type ESGExternalEPGSelectorModel struct {
	ESGEPGSelectorParent
	ID          types.String `tfsdk:"id"`
	ExternalEPG types.Object `tfsdk:"external_epg"`
	Description types.String `tfsdk:"description"`
}

type ESGExternalEPGSelectorIdentityModel struct {
	ESGEPGSelectorParent
	ExternalEPGSchemaID     types.String `tfsdk:"external_epg_schema_id"`
	ExternalEPGTemplateName types.String `tfsdk:"external_epg_template_name"`
	ExternalEPGName         types.String `tfsdk:"external_epg_name"`
}

func (identity ESGExternalEPGSelectorIdentityModel) Reference() types.Object {
	return ESGExternalEPGSelector.referenceValue([]string{identity.ExternalEPGSchemaID.ValueString(),
		identity.ExternalEPGTemplateName.ValueString(), identity.ExternalEPGName.ValueString()})
}
