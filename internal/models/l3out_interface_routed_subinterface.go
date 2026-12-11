package models

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func l3OutRoutedSubinterfaceSchemaFields() l3OutSchemaFields {
	fields := l3OutInterfacePathSchemaFields()
	encapsulation := l3OutObjectField("Encapsulation of the interface.", l3OutEncapsulationIdentityFields())
	resource := encapsulation.resource.(schema.SingleNestedAttribute)
	resource.Optional = false
	encapsulation.resource = resource
	fields["encapsulation"] = encapsulation
	fields["ptp"] = l3OutPTPField()
	return fields
}

func l3OutEncapsulationIdentityFields() l3OutSchemaFields {
	return l3OutSchemaFields{
		"type":  l3OutStringField("Encapsulation type from the interface key.", true),
		"value": l3OutIntField("VLAN ID or VNI from the interface key.", true),
	}
}

func l3OutEncapsulationIdentity(key l3OutInterfaceKey) map[string]attr.Value {
	return map[string]attr.Value{
		"type":  types.StringValue(key.EncapType),
		"value": types.Int64Value(key.EncapValue),
	}
}

type l3OutRoutedSubinterfaceModel struct {
	Encapsulation types.Object
	PTP           types.Object
}

func l3OutRoutedSubinterfaceFromTerraform(attributes map[string]attr.Value) l3OutRoutedSubinterfaceModel {
	return l3OutRoutedSubinterfaceModel{
		PTP: l3OutInterfaceAttribute[types.Object](attributes, "ptp"),
	}
}

func (model *l3OutRoutedSubinterfaceModel) SetFromNDOObject(
	objectType types.ObjectType, iface l3OutWireInterface, attributes map[string]attr.Value,
) error {
	var err error
	model.Encapsulation, err = l3OutInterfaceObjectValue(
		objectType.AttrTypes["encapsulation"].(types.ObjectType), l3OutEncapsulationIdentity(iface.key),
	)
	if err != nil {
		return err
	}
	model.PTP, err = l3OutReadPTP(iface.value, objectType.AttrTypes["ptp"].(types.ObjectType))
	if err != nil {
		return err
	}
	attributes["encapsulation"], attributes["ptp"] = model.Encapsulation, model.PTP
	return nil
}

func (plan l3OutRoutedSubinterfaceModel) ToPayload(value map[string]any, config l3OutRoutedSubinterfaceModel) error {
	if ptp := l3OutConfiguredScalar(plan.PTP, config.PTP); !ptp.IsNull() {
		return l3OutApplyPTP(value, plan.PTP.Attributes(), ptp.Attributes())
	}
	return nil
}
