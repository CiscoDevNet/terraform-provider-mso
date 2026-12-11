package models

import (
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func l3OutFloatingSVIInterfaceSchemaFields() l3OutSchemaFields {
	fields := l3OutInterfaceSchemaFields()
	l3OutAddSVISchemaFields(fields)
	fields["path_attributes"] = l3OutPathAttributesField()
	return fields
}

type l3OutFloatingSVIInterfaceModel struct {
	l3OutSVISettings
	PathAttributes types.Object
}

func l3OutFloatingSVIInterfaceFromTerraform(attributes map[string]attr.Value) l3OutFloatingSVIInterfaceModel {
	return l3OutFloatingSVIInterfaceModel{
		l3OutSVISettings: l3OutSVISettingsFromTerraform(attributes),
		PathAttributes:   l3OutInterfaceAttribute[types.Object](attributes, "path_attributes"),
	}
}

func (model *l3OutFloatingSVIInterfaceModel) SetFromNDOObject(
	objectType types.ObjectType, iface l3OutWireInterface, attributes map[string]attr.Value, previousPaths types.Object,
) error {
	svi, _, err := ndoapi.MapField(iface.value, "svi", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	encapsulationType := objectType.AttrTypes["encapsulation"].(types.ObjectType)
	if err := model.l3OutSVISettings.SetFromNDOObject(svi, iface.key, encapsulationType); err != nil {
		return err
	}
	pathType := objectType.AttrTypes["path_attributes"].(types.ObjectType)
	model.PathAttributes, err = l3OutReadPathAttributes(svi, pathType, previousPaths)
	if err != nil {
		return err
	}
	attributes["encapsulation"], attributes["auto_state"] = model.Encapsulation, model.AutoState
	attributes["path_attributes"] = model.PathAttributes
	return nil
}

func (plan l3OutFloatingSVIInterfaceModel) ToPayload(
	value map[string]any, creating bool, config l3OutFloatingSVIInterfaceModel,
) error {
	svi, exists, err := plan.l3OutSVISettings.ToPayload(value, config.l3OutSVISettings)
	if err != nil {
		return err
	}
	if err := l3OutApplyPathAttributes(svi, plan.PathAttributes, config.PathAttributes); err != nil {
		return err
	}
	if creating || exists || len(svi) > 0 {
		value["svi"] = svi
	}
	return nil
}
