package models

import (
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func l3OutSVIInterfaceSchemaFields() l3OutSchemaFields {
	fields := l3OutInterfacePathSchemaFields()
	l3OutAddSVISchemaFields(fields)
	sideBFields := l3OutAddressFields()
	sideBFields["pod_id"] = l3OutIntField("Resolved pod ID for side B.", true)
	sideBFields["node_id"] = l3OutIntField("Resolved node ID for side B.", true)
	fields["side_b"] = l3OutObjectField("Addresses and computed identity for side B of a VPC SVI.", sideBFields)
	return fields
}

func l3OutAddSVISchemaFields(fields l3OutSchemaFields) {
	encapsulation := l3OutEncapsulationIdentityFields()
	encapsulation["scope"] = l3OutStringField("Encapsulation scope.", false, stringvalidator.OneOf("local", "vrf"))
	encapsulation["mode"] = l3OutStringField(
		"Encapsulation mode.", false, stringvalidator.OneOf("access", "trunk", "trunk_native"),
	)
	fields["encapsulation"] = l3OutObjectField("Encapsulation of the interface.", encapsulation)
	fields["auto_state"] = l3OutBoolField("Enable SVI autostate.")
}

type l3OutSVISettings struct {
	Encapsulation types.Object
	AutoState     types.Bool
}

type l3OutSVIInterfaceModel struct {
	l3OutSVISettings
	SideB types.Object
}

func l3OutSVISettingsFromTerraform(attributes map[string]attr.Value) l3OutSVISettings {
	return l3OutSVISettings{
		Encapsulation: l3OutInterfaceAttribute[types.Object](attributes, "encapsulation"),
		AutoState:     l3OutInterfaceAttribute[types.Bool](attributes, "auto_state"),
	}
}

func l3OutSVIInterfaceFromTerraform(attributes map[string]attr.Value) l3OutSVIInterfaceModel {
	return l3OutSVIInterfaceModel{
		l3OutSVISettings: l3OutSVISettingsFromTerraform(attributes),
		SideB:            l3OutInterfaceAttribute[types.Object](attributes, "side_b"),
	}
}

func (model *l3OutSVISettings) SetFromNDOObject(
	svi map[string]any, key l3OutInterfaceKey, objectType types.ObjectType,
) error {
	var err error
	model.AutoState, err = l3OutReadBool(svi, "autostate", true)
	if err != nil {
		return err
	}
	mode, err := l3OutReadString(svi, "mode")
	if err != nil {
		return err
	}
	if !mode.IsNull() {
		mode = types.StringValue(l3OutInterfaceModes.ToSchema(mode.ValueString()))
	}
	scope, err := l3OutReadString(svi, "encapScope")
	if err != nil {
		return err
	}
	attributes := l3OutEncapsulationIdentity(key)
	attributes["mode"], attributes["scope"] = mode, scope
	model.Encapsulation, err = l3OutInterfaceObjectValue(objectType, attributes)
	return err
}

func (model *l3OutSVIInterfaceModel) SetFromNDOObject(
	objectType types.ObjectType, iface l3OutWireInterface, attributes, previousSideB map[string]attr.Value,
) error {
	svi, _, err := ndoapi.MapField(iface.value, "svi", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	encapsulationType := objectType.AttrTypes["encapsulation"].(types.ObjectType)
	if err := model.l3OutSVISettings.SetFromNDOObject(svi, iface.key, encapsulationType); err != nil {
		return err
	}
	attributes["encapsulation"], attributes["auto_state"] = model.Encapsulation, model.AutoState
	if iface.key.PathType != "vpc" {
		return nil
	}

	sideType := objectType.AttrTypes["side_b"].(types.ObjectType)
	side := l3OutNullAttributes(sideType)
	side["pod_id"], side["node_id"] = types.Int64Value(iface.sideB.Pod), types.Int64Value(iface.sideB.Node)
	if err := l3OutReadInterfaceAddresses(side, sideType, iface.value, "sideBAddresses", previousSideB); err != nil {
		return err
	}
	model.SideB, err = l3OutInterfaceObjectValue(sideType, side)
	if err != nil {
		return err
	}
	attributes["side_b"] = model.SideB
	return nil
}

func (plan l3OutSVISettings) ToPayload(
	value map[string]any, config l3OutSVISettings,
) (map[string]any, bool, error) {
	current, exists, err := ndoapi.MapField(value, "svi", ndoapi.OptionalField)
	if err != nil {
		return nil, false, err
	}
	svi := l3OutCloneObject(current)
	l3OutSetBool(svi, "autostate", plan.AutoState, config.AutoState, true)
	if encapsulation := l3OutConfiguredScalar(plan.Encapsulation, config.Encapsulation); !encapsulation.IsNull() {
		plannedAttributes, configuredAttributes := plan.Encapsulation.Attributes(), encapsulation.Attributes()
		planMode := l3OutInterfaceAttribute[types.String](plannedAttributes, "mode")
		configMode := l3OutInterfaceAttribute[types.String](configuredAttributes, "mode")
		planScope := l3OutInterfaceAttribute[types.String](plannedAttributes, "scope")
		configScope := l3OutInterfaceAttribute[types.String](configuredAttributes, "scope")
		l3OutSetString(svi, "mode", planMode, configMode, l3OutInterfaceModes.ToAPI)
		l3OutSetString(svi, "encapScope", planScope, configScope, nil)
	}
	return svi, exists, nil
}

func (plan l3OutSVIInterfaceModel) ToPayload(
	value map[string]any, creating bool, pathType string, config l3OutSVIInterfaceModel,
) error {
	svi, exists, err := plan.l3OutSVISettings.ToPayload(value, config.l3OutSVISettings)
	if err != nil {
		return err
	}
	if creating || exists || len(svi) > 0 {
		value["svi"] = svi
	}

	if sideB := l3OutConfiguredScalar(plan.SideB, config.SideB); !sideB.IsNull() {
		if pathType != "vpc" {
			return fmt.Errorf("side_b addresses require a VPC SVI")
		}
		return l3OutApplyInterfaceAddresses(value, "sideBAddresses", plan.SideB.Attributes(), sideB.Attributes())
	}
	return nil
}
