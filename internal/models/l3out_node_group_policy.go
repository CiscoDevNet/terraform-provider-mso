package models

import (
	"context"
	"fmt"
	"maps"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// NodeGroupPolicyModel is shared by standalone policies and the parent node_groups map.
type NodeGroupPolicyModel struct {
	Description           types.String `tfsdk:"description"`
	NodeRoutingPolicyUUID types.String `tfsdk:"node_routing_policy_uuid"`
	TargetDSCP            types.String `tfsdk:"target_dscp"`
	BFDMultiHop           types.Object `tfsdk:"bfd_multi_hop"`
}

// L3OutNodeGroupPolicyModel manages one named nodeGroups entry.
type L3OutNodeGroupPolicyModel struct {
	ID         types.String `tfsdk:"id"`
	TemplateID types.String `tfsdk:"template_id"`
	L3OutUUID  types.String `tfsdk:"l3out_uuid"`
	Name       types.String `tfsdk:"name"`
	NodeGroupPolicyModel
}

type L3OutNodeGroupPolicyResourceIdentityModel struct {
	TemplateID types.String `tfsdk:"template_id"`
	L3OutUUID  types.String `tfsdk:"l3out_uuid"`
	Name       types.String `tfsdk:"name"`
}

func (identity L3OutNodeGroupPolicyResourceIdentityModel) ID() string {
	return fmt.Sprintf(
		"%s/%s/%s",
		identity.TemplateID.ValueString(),
		identity.L3OutUUID.ValueString(),
		identity.Name.ValueString(),
	)
}

func L3OutNodeGroupPolicyResourceIdentitySchema() identityschema.Schema {
	return identityschema.Schema{Attributes: map[string]identityschema.Attribute{
		"template_id": identityschema.StringAttribute{
			RequiredForImport: true,
			Description:       "UUID of the L3Out template.",
		},
		"l3out_uuid": identityschema.StringAttribute{
			RequiredForImport: true,
			Description:       "UUID of the parent L3Out.",
		},
		"name": identityschema.StringAttribute{
			RequiredForImport: true,
			Description:       "Name of the node group policy.",
		},
	}}
}

func (data L3OutNodeGroupPolicyModel) Path() ndoapi.Path {
	return NewL3OutPath(data.L3OutUUID.ValueString(), "").WithSteps(ndoapi.PathStep{
		Field: "nodeGroups",
		Selector: &ndoapi.ObjectSelector{
			Keys: []ndoapi.ObjectIdentifier{{Field: "name", Value: data.Name.ValueString()}},
		},
	})
}

func (data *L3OutNodeGroupPolicyModel) SetFromNDOObject(ctx context.Context, templateID, l3outUUID string, object map[string]any, previous L3OutNodeGroupPolicyModel, diagnostics *diag.Diagnostics) error {
	name, _, err := ndoapi.StringField(object, "name", ndoapi.RequiredNonEmptyField)
	if err != nil {
		return err
	}
	data.TemplateID = types.StringValue(templateID)
	data.L3OutUUID = types.StringValue(l3outUUID)
	data.Name = types.StringValue(name)
	data.ID = types.StringValue((L3OutNodeGroupPolicyResourceIdentityModel{
		TemplateID: data.TemplateID,
		L3OutUUID:  data.L3OutUUID,
		Name:       data.Name,
	}).ID())
	return data.NodeGroupPolicyModel.SetFromNDOObject(ctx, object, previous.NodeGroupPolicyModel, diagnostics)
}

func (data *NodeGroupPolicyModel) SetFromNDOObject(ctx context.Context, object map[string]any, previous NodeGroupPolicyModel, diagnostics *diag.Diagnostics) error {
	description, exists, err := ndoapi.StringField(object, "description", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	data.Description = tfplugin.StringOrEmpty(description, exists, nil)
	policy, exists, err := ndoapi.StringField(object, "nodeRoutingPolicyRef", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	data.NodeRoutingPolicyUUID = tfplugin.StringOrEmpty(policy, exists, nil)
	target, exists, err := ndoapi.StringField(object, "targetDscp", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	data.TargetDSCP = tfplugin.StringOrNull(target, exists, targetDSCPTranslation.ToSchema)
	data.BFDMultiHop, err = nodeGroupBFDFromNDO(ctx, object, previous.BFDMultiHop, diagnostics)
	return err
}

// PreserveAuthenticationKey carries a known state-only secret into the refresh
// model when the configured BFD object omits its key during an update.
func (data *NodeGroupPolicyModel) PreserveAuthenticationKey(ctx context.Context, previous NodeGroupPolicyModel, diagnostics *diag.Diagnostics) {
	if data.BFDMultiHop.IsNull() || data.BFDMultiHop.IsUnknown() ||
		previous.BFDMultiHop.IsNull() || previous.BFDMultiHop.IsUnknown() {
		return
	}
	key, ok := data.BFDMultiHop.Attributes()["key"].(types.String)
	if !ok || !key.IsUnknown() {
		return
	}
	previousKey, ok := previous.BFDMultiHop.Attributes()["key"].(types.String)
	if !ok || previousKey.IsUnknown() {
		return
	}
	attributes := maps.Clone(data.BFDMultiHop.Attributes())
	attributes["key"] = previousKey
	value, conversionDiagnostics := types.ObjectValue(data.BFDMultiHop.AttributeTypes(ctx), attributes)
	diagnostics.Append(conversionDiagnostics...)
	data.BFDMultiHop = value
}

func (data NodeGroupPolicyModel) DataSourceValue(ctx context.Context, diagnostics *diag.Diagnostics) NodeGroupPolicyModel {
	attributeTypes := maps.Clone(nodeGroupBFDMultiHopTypes)
	delete(attributeTypes, "key")
	if data.BFDMultiHop.IsNull() {
		data.BFDMultiHop = types.ObjectNull(attributeTypes)
		return data
	}
	if data.BFDMultiHop.IsUnknown() {
		data.BFDMultiHop = types.ObjectUnknown(attributeTypes)
		return data
	}
	attributes := maps.Clone(data.BFDMultiHop.Attributes())
	delete(attributes, "key")
	value, conversionDiagnostics := types.ObjectValue(attributeTypes, attributes)
	diagnostics.Append(conversionDiagnostics...)
	data.BFDMultiHop = value
	return data
}

func (data L3OutNodeGroupPolicyModel) DataSourceValue(ctx context.Context, diagnostics *diag.Diagnostics) L3OutNodeGroupPolicyModel {
	data.NodeGroupPolicyModel = data.NodeGroupPolicyModel.DataSourceValue(ctx, diagnostics)
	return data
}

func (data L3OutNodeGroupPolicyModel) ToPayload(ctx context.Context, configuration L3OutNodeGroupPolicyModel, diagnostics *diag.Diagnostics) map[string]any {
	payload := data.NodeGroupPolicyModel.ToPayload(ctx, configuration.NodeGroupPolicyModel, diagnostics)
	payload["name"] = data.Name.ValueString()
	return payload
}

func (data NodeGroupPolicyModel) ToPayload(ctx context.Context, configuration NodeGroupPolicyModel, diagnostics *diag.Diagnostics) map[string]any {
	payload := map[string]any{}
	if value := tfplugin.KnownStringPointer(data.Description); value != nil {
		payload["description"] = *value
	}
	if value := tfplugin.KnownStringPointer(data.NodeRoutingPolicyUUID); value != nil && *value != "" {
		payload["nodeRoutingPolicyRef"] = *value
	}
	if value := tfplugin.KnownStringPointer(data.TargetDSCP); value != nil {
		payload["targetDscp"] = targetDSCPTranslation.ToAPI(*value)
	}
	if !configuration.BFDMultiHop.IsNull() {
		planned := nodeGroupBFDFromTerraform(ctx, data.BFDMultiHop, diagnostics)
		if planned.Enabled.ValueBool() {
			payload["bfdMultiHop"] = planned.payload()
		}
	}
	return payload
}

func (plan L3OutNodeGroupPolicyModel) AddPatchOperations(ctx context.Context, existing map[string]any, operations *ndoapi.PatchOperations, configuration, state L3OutNodeGroupPolicyModel, diagnostics *diag.Diagnostics) error {
	return plan.NodeGroupPolicyModel.AddPatchOperations(
		ctx, existing, operations, configuration.NodeGroupPolicyModel, state.NodeGroupPolicyModel, diagnostics,
	)
}

func (plan NodeGroupPolicyModel) AddPatchOperations(ctx context.Context, existing map[string]any, operations *ndoapi.PatchOperations, configuration, state NodeGroupPolicyModel, diagnostics *diag.Diagnostics) error {
	if !configuration.Description.IsNull() {
		operations.SetString("description", tfplugin.KnownStringPointer(plan.Description), nil, true)
	}
	if !configuration.NodeRoutingPolicyUUID.IsNull() {
		operations.SetString("nodeRoutingPolicyRef", tfplugin.KnownStringPointer(plan.NodeRoutingPolicyUUID), nil, true)
	}
	if !configuration.TargetDSCP.IsNull() {
		operations.SetString(
			"targetDscp",
			tfplugin.KnownStringPointer(plan.TargetDSCP),
			targetDSCPTranslation.ToAPI,
			false,
		)
	}
	return setNodeGroupBFDOperations(
		ctx, existing, operations, plan.BFDMultiHop, configuration.BFDMultiHop, state.BFDMultiHop, diagnostics,
	)
}

func L3OutNodeGroupPolicyResourceSchema() schema.Schema {
	attributes := nodeGroupPolicyResourceAttributes()
	attributes["id"] = schema.StringAttribute{
		Computed:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		MarkdownDescription: "Stable identity composed of the template UUID, L3Out UUID, and group name.",
	}
	for _, name := range []string{"template_id", "l3out_uuid", "name"} {
		attribute := schema.StringAttribute{
			Required:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
		}
		switch name {
		case "template_id":
			attribute.MarkdownDescription = "UUID of the L3Out template."
		case "l3out_uuid":
			attribute.MarkdownDescription = "UUID of the parent L3Out."
		case "name":
			attribute.Validators = []validator.String{stringvalidator.LengthAtLeast(1)}
			attribute.MarkdownDescription = "Name of the node group policy within its L3Out."
		}
		attributes[name] = attribute
	}
	return schema.Schema{
		MarkdownDescription: "Manages one node group policy on an L3Out.",
		Attributes:          attributes,
	}
}

func nodeGroupPolicyResourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"description": schema.StringAttribute{
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			MarkdownDescription: "Description of the node group policy. Set to an empty string to clear the description.",
		},
		"node_routing_policy_uuid": schema.StringAttribute{
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			MarkdownDescription: "UUID of the tenant node routing policy. Set to an empty string to remove the node routing policy association.",
		},
		"target_dscp": targetDSCPResourceAttribute("DSCP level of the node group policy."),
		"bfd_multi_hop": schema.SingleNestedAttribute{
			Optional: true,
			Computed: true,
			PlanModifiers: []planmodifier.Object{
				objectplanmodifier.UseNonNullStateForUnknown(),
				tfplugin.UseConfiguredDisabledObject("enabled"),
			},
			Validators: []validator.Object{
				tfplugin.RequireAttributesWhenEnabled("enabled"),
			},
			Attributes:          nodeGroupBFDResourceAttributes(),
			MarkdownDescription: "Multi-hop BFD authentication settings. Omit to preserve the settings; an empty object or enabled=false removes them.",
		},
	}
}

func L3OutNodeGroupPolicyDataSourceSchema() datasourceschema.Schema {
	attributes := nodeGroupPolicyDataSourceAttributes()
	attributes["id"] = datasourceschema.StringAttribute{
		Computed:            true,
		MarkdownDescription: "Stable identity composed of the template UUID, L3Out UUID, and group name.",
	}
	for name, description := range map[string]string{
		"template_id": "UUID of the L3Out template.",
		"l3out_uuid":  "UUID of the parent L3Out.",
		"name":        "Name of the node group policy.",
	} {
		attribute := datasourceschema.StringAttribute{
			Required:            true,
			MarkdownDescription: description,
		}
		if name == "name" {
			attribute.Validators = []validator.String{stringvalidator.LengthAtLeast(1)}
		}
		attributes[name] = attribute
	}
	return datasourceschema.Schema{
		MarkdownDescription: "Reads one node group policy on an L3Out.",
		Attributes:          attributes,
	}
}

func nodeGroupPolicyDataSourceAttributes() map[string]datasourceschema.Attribute {
	return map[string]datasourceschema.Attribute{
		"description": datasourceschema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Description of the node group policy.",
		},
		"node_routing_policy_uuid": datasourceschema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "UUID of the referenced tenant node routing policy.",
		},
		"target_dscp": datasourceschema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "DSCP level of the node group policy.",
		},
		"bfd_multi_hop": datasourceschema.SingleNestedAttribute{
			Computed:            true,
			Attributes:          nodeGroupBFDDataSourceAttributes(),
			MarkdownDescription: "Multi-hop BFD authentication settings.",
		},
	}
}
