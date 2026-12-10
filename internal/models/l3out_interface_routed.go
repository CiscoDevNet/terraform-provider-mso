package models

import (
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func l3OutRoutedInterfaceSchemaFields() l3OutSchemaFields {
	fields := l3OutInterfacePathSchemaFields()
	fields["ptp"] = l3OutPTPField()
	fields["micro_bfd"] = l3OutMicroBFDField()
	return fields
}

func l3OutPTPField() l3OutField {
	field := l3OutObjectField("Precision Time Protocol settings.", l3OutSchemaFields{
		"mode": l3OutStringField("PTP mode.", false,
			stringvalidator.OneOf("multicast_dynamic", "multicast_master", "unicast_master")),
		"source_address":       l3OutStringField("PTP source IP address.", false),
		"unicast_destinations": l3OutStringListField("PTP unicast destination IP addresses."),
		"user_profile_uuid":    l3OutStringField("UUID of the PTP user profile.", false),
	})
	resource := field.resource.(schema.SingleNestedAttribute)
	resource.PlanModifiers = []planmodifier.Object{tfplugin.UseConfiguredEmptyObject(map[string]attr.Value{
		"user_profile_uuid":    types.StringValue(""),
		"unicast_destinations": l3OutStringList(nil),
	})}
	field.resource = resource
	return field
}

func l3OutMicroBFDField() l3OutField {
	field := l3OutObjectField("Micro-BFD settings for a routed port channel. An empty object disables micro-BFD.",
		l3OutSchemaFields{
			"enabled":     l3OutBoolField("Enable micro-BFD."),
			"address":     l3OutStringField("Micro-BFD IP address.", false),
			"start_timer": l3OutIntField("Micro-BFD start timer.", false),
		})
	resource := field.resource.(schema.SingleNestedAttribute)
	resource.PlanModifiers = []planmodifier.Object{tfplugin.UseConfiguredDisabledObject("enabled")}
	resource.Validators = []validator.Object{
		tfplugin.AllowAttributesOnlyWhenValue("enabled", []attr.Value{types.BoolValue(true)}, nil, "address", "start_timer"),
	}
	field.resource = resource
	return field
}

type l3OutPTPModel struct {
	Mode                types.String
	SourceAddress       types.String
	UnicastDestinations types.List
	UserProfileUUID     types.String
}

func l3OutPTPFromTerraform(attributes map[string]attr.Value) l3OutPTPModel {
	return l3OutPTPModel{
		Mode:                l3OutInterfaceAttribute[types.String](attributes, "mode"),
		SourceAddress:       l3OutInterfaceAttribute[types.String](attributes, "source_address"),
		UnicastDestinations: l3OutInterfaceAttribute[types.List](attributes, "unicast_destinations"),
		UserProfileUUID:     l3OutInterfaceAttribute[types.String](attributes, "user_profile_uuid"),
	}
}

func l3OutReadPTP(object map[string]any, objectType types.ObjectType) (types.Object, error) {
	ptp, _, err := ndoapi.MapField(object, "ptpConfig", ndoapi.OptionalField)
	if err != nil {
		return types.Object{}, err
	}
	mode, err := l3OutReadString(ptp, "mode")
	if err != nil {
		return types.Object{}, err
	}
	if !mode.IsNull() {
		mode = types.StringValue(l3OutInterfaceModes.ToSchema(mode.ValueString()))
	}
	source, err := l3OutReadString(ptp, "srcIP")
	if err != nil {
		return types.Object{}, err
	}
	destinations, _, err := l3OutReadStringList(ptp, "destIPs")
	if err != nil {
		return types.Object{}, err
	}
	profile, err := l3OutReadString(ptp, "ptpProfileRef")
	if err != nil {
		return types.Object{}, err
	}
	if profile.IsNull() {
		profile = types.StringValue("")
	}
	return l3OutInterfaceObjectValue(objectType, map[string]attr.Value{
		"mode":                 mode,
		"source_address":       source,
		"unicast_destinations": l3OutStringList(destinations),
		"user_profile_uuid":    profile,
	})
}

func l3OutReadMicroBFD(object map[string]any, objectType types.ObjectType) (types.Object, error) {
	bfd, enabled, err := ndoapi.MapField(object, "microBfd", ndoapi.OptionalField)
	if err != nil {
		return types.Object{}, err
	}
	address, err := l3OutReadString(bfd, "address")
	if err != nil {
		return types.Object{}, err
	}
	startTimer, err := l3OutReadInt64(bfd, "startTimer")
	if err != nil {
		return types.Object{}, err
	}
	return l3OutInterfaceObjectValue(objectType, map[string]attr.Value{
		"enabled":     types.BoolValue(enabled),
		"address":     address,
		"start_timer": startTimer,
	})
}

func l3OutApplyPTP(value map[string]any, plan, config map[string]attr.Value) error {
	configured := l3OutPTPFromTerraform(config)
	if configured.Mode.IsNull() && configured.SourceAddress.IsNull() &&
		configured.UnicastDestinations.IsNull() && configured.UserProfileUUID.IsNull() {
		delete(value, "ptpConfig")
		return nil
	}

	current, exists, err := ndoapi.MapField(value, "ptpConfig", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	ptp := l3OutCloneObject(current)
	planned := l3OutPTPFromTerraform(plan)
	l3OutSetString(ptp, "mode", planned.Mode, configured.Mode, l3OutInterfaceModes.ToAPI)
	l3OutSetString(ptp, "srcIP", planned.SourceAddress, configured.SourceAddress, nil)
	l3OutSetString(ptp, "ptpProfileRef", planned.UserProfileUUID, configured.UserProfileUUID, nil)

	destinations, err := l3OutConfiguredStringList(planned.UnicastDestinations, configured.UnicastDestinations)
	if err != nil {
		return fmt.Errorf("ptp.unicast_destinations: %w", err)
	}
	if destinations != nil {
		if len(destinations) == 0 {
			delete(ptp, "destIPs")
		} else {
			ptp["destIPs"] = destinations
		}
	}
	profile := l3OutConfiguredScalar(planned.UserProfileUUID, configured.UserProfileUUID)
	if !profile.IsNull() && !profile.IsUnknown() && profile.ValueString() == "" {
		delete(ptp, "ptpProfileRef")
	}
	if exists || len(ptp) > 0 {
		value["ptpConfig"] = ptp
	}
	return nil
}

func l3OutApplyMicroBFD(value map[string]any, plan, config map[string]attr.Value) error {
	configEnabled := l3OutInterfaceAttribute[types.Bool](config, "enabled")
	planEnabled := l3OutInterfaceAttribute[types.Bool](plan, "enabled")
	enabled := l3OutConfiguredScalar(planEnabled, configEnabled)
	if configEnabled.IsUnknown() && enabled.IsNull() {
		return nil
	}
	if !enabled.ValueBool() {
		delete(value, "microBfd")
		return nil
	}

	current, _, err := ndoapi.MapField(value, "microBfd", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	bfd := l3OutCloneObject(current)
	planAddress := l3OutInterfaceAttribute[types.String](plan, "address")
	configAddress := l3OutInterfaceAttribute[types.String](config, "address")
	planTimer := l3OutInterfaceAttribute[types.Int64](plan, "start_timer")
	configTimer := l3OutInterfaceAttribute[types.Int64](config, "start_timer")
	l3OutSetString(bfd, "address", planAddress, configAddress, nil)
	l3OutSetInt64(bfd, "startTimer", planTimer, configTimer)
	value["microBfd"] = bfd
	return nil
}

type l3OutRoutedInterfaceModel struct {
	PTP      types.Object
	MicroBFD types.Object
}

func l3OutRoutedInterfaceFromTerraform(attributes map[string]attr.Value) l3OutRoutedInterfaceModel {
	return l3OutRoutedInterfaceModel{
		PTP:      l3OutInterfaceAttribute[types.Object](attributes, "ptp"),
		MicroBFD: l3OutInterfaceAttribute[types.Object](attributes, "micro_bfd"),
	}
}

func (model *l3OutRoutedInterfaceModel) SetFromNDOObject(
	objectType types.ObjectType, iface l3OutWireInterface, attributes map[string]attr.Value,
) error {
	ptp, err := l3OutReadPTP(iface.value, objectType.AttrTypes["ptp"].(types.ObjectType))
	if err != nil {
		return err
	}
	model.PTP = ptp
	attributes["ptp"] = ptp
	if iface.key.PathType == "pc" {
		bfd, err := l3OutReadMicroBFD(iface.value, objectType.AttrTypes["micro_bfd"].(types.ObjectType))
		if err != nil {
			return err
		}
		model.MicroBFD = bfd
		attributes["micro_bfd"] = bfd
	}
	return nil
}

func (plan l3OutRoutedInterfaceModel) ToPayload(
	value map[string]any, pathType string, config l3OutRoutedInterfaceModel,
) error {
	if ptp := l3OutConfiguredScalar(plan.PTP, config.PTP); !ptp.IsNull() {
		if err := l3OutApplyPTP(value, plan.PTP.Attributes(), ptp.Attributes()); err != nil {
			return err
		}
	}
	if bfd := l3OutConfiguredScalar(plan.MicroBFD, config.MicroBFD); !bfd.IsNull() {
		if pathType != "pc" {
			return fmt.Errorf("micro_bfd requires a routed port channel")
		}
		return l3OutApplyMicroBFD(value, plan.MicroBFD.Attributes(), bfd.Attributes())
	}
	return nil
}
