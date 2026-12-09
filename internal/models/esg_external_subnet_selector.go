package models

import "github.com/hashicorp/terraform-plugin-framework/types"

// ESGExternalSubnetSelectorModel adds external-subnet sharing to the common fields.
type ESGExternalSubnetSelectorModel struct {
	ESGSubnetSelectorModel
	Shared types.Bool `tfsdk:"shared"`
}

func (model ESGExternalSubnetSelectorModel) Entry() ESGSubnetSelectorEntry {
	return ESGSubnetSelectorEntry{IP: model.IP.ValueString(), Description: model.Description, Shared: model.Shared}
}

// SetFromNDOObject retains a confirmed identity even when a mutable field cannot be decoded.
func (model *ESGExternalSubnetSelectorModel) SetFromNDOObject(
	identity ESGSubnetSelectorIdentity, kind ESGSubnetSelectorKind, object map[string]any,
) error {
	entry, err := esgSubnetSelectorEntryFromNDO(kind, object)
	if entry.IP != "" {
		identity.IP = types.StringValue(entry.IP)
		model.ESGSubnetSelectorIdentity = identity
		model.ID = types.StringValue(identity.ID())
	}
	if err != nil {
		return err
	}
	model.Description = entry.Description
	model.Shared = entry.Shared
	return nil
}
