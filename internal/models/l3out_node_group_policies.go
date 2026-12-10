package models

import (
	"context"
	"fmt"
	"slices"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// NodeGroupPoliciesModel represents nodeGroups by their unique name.
// A nil map is unmanaged; an empty non-nil map clears the collection.
type NodeGroupPoliciesModel map[string]l3OutNodeGroupModel

// l3OutNodeGroupModel represents one entry in the aggregate L3Out's node_groups map.
type l3OutNodeGroupModel struct {
	NodeGroupPolicyModel
	BGPPeers types.Map `tfsdk:"bgp_peers"`
}

// PreserveNodeGroupKeys carries known resource secrets into the refresh model.
func (data *L3OutModel) PreserveNodeGroupKeys(ctx context.Context, previous L3OutModel, diagnostics *diag.Diagnostics) {
	if data.NodeGroups.IsNull() || data.NodeGroups.IsUnknown() {
		return
	}
	groups := NodeGroupPoliciesFromTerraform(ctx, data.NodeGroups, diagnostics)
	previousGroups := NodeGroupPoliciesFromTerraform(ctx, previous.NodeGroups, diagnostics)
	if diagnostics.HasError() {
		return
	}
	for name, group := range groups {
		group.PreserveAuthenticationKey(ctx, previousGroups[name].NodeGroupPolicyModel, diagnostics)
		groups[name] = group
	}
	data.NodeGroups = groups.TerraformValue(ctx, diagnostics)
}

func nodeGroupPolicyObjectType() attr.Type {
	return nodeGroupPoliciesResourceAttribute().NestedObject.Type()
}

func nodeGroupPolicyDataSourceObjectType() attr.Type {
	return nodeGroupPoliciesDataSourceAttribute().NestedObject.Type()
}

func NodeGroupPoliciesFromTerraform(ctx context.Context, value types.Map, diagnostics *diag.Diagnostics) NodeGroupPoliciesModel {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	policies := make(NodeGroupPoliciesModel, len(value.Elements()))
	diagnostics.Append(value.ElementsAs(ctx, &policies, false)...)
	return policies
}

func (policies NodeGroupPoliciesModel) TerraformValue(ctx context.Context, diagnostics *diag.Diagnostics) types.Map {
	value, conversionDiagnostics := types.MapValueFrom(
		ctx,
		nodeGroupPolicyObjectType(),
		map[string]l3OutNodeGroupModel(policies),
	)
	diagnostics.Append(conversionDiagnostics...)
	return value
}

func (policies NodeGroupPoliciesModel) DataSourceValue(ctx context.Context, diagnostics *diag.Diagnostics) types.Map {
	result := make(map[string]l3OutNodeGroupModel, len(policies))
	for name, policy := range policies {
		policy.NodeGroupPolicyModel = policy.NodeGroupPolicyModel.DataSourceValue(ctx, diagnostics)
		policy.BGPPeers = l3OutBGPPeersDataSourceValue(policy.BGPPeers, diagnostics)
		result[name] = policy
	}
	value, conversionDiagnostics := types.MapValueFrom(ctx, nodeGroupPolicyDataSourceObjectType(), result)
	diagnostics.Append(conversionDiagnostics...)
	return value
}

func (policies *NodeGroupPoliciesModel) SetFromNDOObject(ctx context.Context, object map[string]any, previous NodeGroupPoliciesModel, diagnostics *diag.Diagnostics) error {
	items, _, err := ndoapi.ListField(object, "nodeGroups", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	result := make(NodeGroupPoliciesModel, len(items))
	for index, item := range items {
		group, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("NDO nodeGroups[%d] has unexpected type %T", index, item)
		}
		name, _, err := ndoapi.StringField(group, "name", ndoapi.RequiredNonEmptyField)
		if err != nil {
			return fmt.Errorf("NDO nodeGroups[%d]: %w", index, err)
		}
		if _, exists := result[name]; exists {
			return fmt.Errorf("NDO nodeGroups contains duplicate name %q", name)
		}
		var policy l3OutNodeGroupModel
		if err := policy.SetFromNDOObject(ctx, group, previous[name].NodeGroupPolicyModel, diagnostics); err != nil {
			return fmt.Errorf("NDO nodeGroups[%d]: %w", index, err)
		}
		if diagnostics.HasError() {
			return nil
		}
		policy.BGPPeers, err = l3OutBGPPeersFromNDO(group, previous[name].BGPPeers)
		if err != nil {
			return fmt.Errorf("NDO nodeGroups[%d]: %w", index, err)
		}
		result[name] = policy
	}
	*policies = result
	return nil
}

func (policies NodeGroupPoliciesModel) ToPayload(ctx context.Context, configuration NodeGroupPoliciesModel, diagnostics *diag.Diagnostics) []map[string]any {
	if policies == nil {
		return nil
	}
	names := make([]string, 0, len(policies))
	for name := range policies {
		names = append(names, name)
	}
	slices.Sort(names)
	payload := make([]map[string]any, 0, len(names))
	for _, name := range names {
		group := policies[name].inlinePayload(ctx, name, configuration[name], diagnostics)
		group["name"] = name
		payload = append(payload, group)
	}
	return payload
}

func (policies NodeGroupPoliciesModel) AddPatchOperations(ctx context.Context, existing map[string]any, operations *ndoapi.PatchOperations, parentPath string, configuration, state NodeGroupPoliciesModel, diagnostics *diag.Diagnostics) error {
	if policies == nil {
		return nil
	}
	items, exists, err := ndoapi.ListField(existing, "nodeGroups", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	if !exists {
		if len(policies) > 0 {
			operations.Set("nodeGroups", policies.ToPayload(ctx, configuration, diagnostics))
		}
		return nil
	}
	current := make(map[string]map[string]any, len(items))
	indexes := make(map[string]int, len(items))
	for index, item := range items {
		group, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("NDO nodeGroups[%d] has unexpected type %T", index, item)
		}
		name, _, err := ndoapi.StringField(group, "name", ndoapi.RequiredNonEmptyField)
		if err != nil {
			return fmt.Errorf("NDO nodeGroups[%d]: %w", index, err)
		}
		if _, duplicate := current[name]; duplicate {
			return fmt.Errorf("NDO nodeGroups contains duplicate name %q", name)
		}
		current[name] = group
		indexes[name] = index
	}

	// Update existing groups while their indexes still match the NDO response.
	names := make([]string, 0, len(policies))
	for name := range policies {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		group, found := current[name]
		if !found {
			continue
		}
		groupPath := fmt.Sprintf("%s/nodeGroups/%d", parentPath, indexes[name])
		groupOperations := ndoapi.NewPatchOperations(group, groupPath)
		if err := policies[name].AddPatchOperations(
			ctx,
			group,
			groupOperations,
			configuration[name].NodeGroupPolicyModel,
			state[name].NodeGroupPolicyModel,
			diagnostics,
		); err != nil {
			return fmt.Errorf("NDO node group %q: %w", name, err)
		}
		peerSnapshot := make(map[string]any)
		if peers, exists := group[l3OutBGPPeersField]; exists {
			peerSnapshot[l3OutBGPPeersField] = peers
		}
		desiredPeers := l3OutCloneObject(peerSnapshot)
		if err := l3OutApplyBGPPeers(
			desiredPeers, policies[name].BGPPeers, configuration[name].BGPPeers, state[name].BGPPeers,
		); err != nil {
			return fmt.Errorf("NDO node group %q: %w", name, err)
		}
		if err := patchL3OutWireObject(groupOperations, groupPath, peerSnapshot, desiredPeers); err != nil {
			return fmt.Errorf("NDO node group %q: %w", name, err)
		}
		operations.Append(groupOperations.Operations()...)
	}
	// Append new groups without changing existing indexes.
	for _, name := range names {
		if _, found := current[name]; found {
			continue
		}
		group := policies[name].inlinePayload(ctx, name, configuration[name], diagnostics)
		group["name"] = name
		operations.Append(ndoapi.NewPatchPayload("add", fmt.Sprintf("%s/nodeGroups/-", parentPath), group))
	}
	// Remove existing groups last, from highest index to lowest.
	for index := len(items) - 1; index >= 0; index-- {
		group := items[index].(map[string]any)
		name, _, _ := ndoapi.StringField(group, "name", ndoapi.RequiredNonEmptyField)
		if _, configured := policies[name]; !configured {
			operations.Append(ndoapi.NewRemovePatchPayload(fmt.Sprintf("%s/nodeGroups/%d", parentPath, index)))
		}
	}
	return nil
}

func (plan l3OutNodeGroupModel) inlinePayload(
	ctx context.Context, name string, config l3OutNodeGroupModel, diagnostics *diag.Diagnostics,
) map[string]any {
	payload := plan.NodeGroupPolicyModel.ToPayload(ctx, config.NodeGroupPolicyModel, diagnostics)
	if err := l3OutApplyBGPPeers(payload, plan.BGPPeers, config.BGPPeers, types.Map{}); err != nil {
		diagnostics.AddAttributeError(
			path.Root("node_groups").AtMapKey(name).AtName("bgp_peers"), "Invalid L3Out BGP peers", err.Error(),
		)
	}
	return payload
}

func nodeGroupPoliciesResourceAttribute() schema.MapNestedAttribute {
	fields := nodeGroupPolicyResourceAttributes()
	fields["bgp_peers"] = l3OutBGPPeersSchemaField().resource
	return schema.MapNestedAttribute{
		Optional: true,
		Computed: true,
		NestedObject: schema.NestedAttributeObject{
			Attributes: fields,
		},
		PlanModifiers: []planmodifier.Map{
			mapplanmodifier.UseStateForUnknown(),
		},
		Validators: []validator.Map{
			mapvalidator.KeysAre(stringvalidator.LengthAtLeast(1)),
			mapvalidator.NoNullValues(),
		},
		MarkdownDescription: "Node group policies on the L3Out, keyed by name.",
	}
}

func nodeGroupPoliciesDataSourceAttribute() datasourceschema.MapNestedAttribute {
	fields := nodeGroupPolicyDataSourceAttributes()
	fields["bgp_peers"] = l3OutBGPPeersSchemaField().dataSource
	return datasourceschema.MapNestedAttribute{
		Computed: true,
		NestedObject: datasourceschema.NestedAttributeObject{
			Attributes: fields,
		},
		MarkdownDescription: "Node group policies keyed by name on the L3Out.",
	}
}
