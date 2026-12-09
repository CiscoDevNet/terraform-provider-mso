package tfplugin

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestRequireObjectOnCreate(t *testing.T) {
	resourceType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}
	absent := tftypes.NewValue(resourceType, nil)
	present := tftypes.NewValue(resourceType, map[string]tftypes.Value{})
	objectType := map[string]attr.Type{"name": types.StringType}
	omitted := types.ObjectNull(objectType)
	configured := types.ObjectValueMust(objectType, map[string]attr.Value{"name": types.StringValue("example")})
	unknown := types.ObjectUnknown(objectType)
	attributePath := path.Root("reference")
	missing := diag.Diagnostics{diag.NewAttributeErrorDiagnostic(
		attributePath,
		"Missing Required Attribute",
		"Set this attribute when creating or replacing the resource.",
	)}

	for _, test := range []struct {
		name        string
		state, plan tftypes.Value
		config      types.Object
		want        diag.Diagnostics
	}{
		{name: "create with omitted object", state: absent, plan: present, config: omitted, want: missing},
		{name: "create with configured object", state: absent, plan: present, config: configured},
		{name: "create with unknown object", state: absent, plan: present, config: unknown},
		{name: "update with omitted object", state: present, plan: present, config: omitted},
		{name: "destroy without configuration", state: present, plan: absent, config: omitted},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := &planmodifier.ObjectResponse{PlanValue: unknown}
			RequireObjectOnCreate().PlanModifyObject(t.Context(), planmodifier.ObjectRequest{
				Path:        attributePath,
				State:       tfsdk.State{Raw: test.state},
				Plan:        tfsdk.Plan{Raw: test.plan},
				ConfigValue: test.config,
				PlanValue:   unknown,
			}, response)
			if !response.Diagnostics.Equal(test.want) {
				t.Fatalf("diagnostics: got %v, want %v", response.Diagnostics, test.want)
			}
			if !response.PlanValue.Equal(unknown) {
				t.Fatalf("expected the plan value to remain unknown, got %v", response.PlanValue)
			}
		})
	}
}

func TestUseConfiguredDisabledObject(t *testing.T) {
	attributeTypes := map[string]attr.Type{
		"enabled":     types.BoolType,
		"name":        types.StringType,
		"description": types.StringType,
	}
	object := func(enabled types.Bool, name, description types.String) types.Object {
		return types.ObjectValueMust(attributeTypes, map[string]attr.Value{
			"enabled":     enabled,
			"name":        name,
			"description": description,
		})
	}
	previous := object(types.BoolValue(true), types.StringValue("previous"), types.StringValue("previous description"))
	disabled := object(types.BoolValue(false), types.StringNull(), types.StringNull())
	tests := []struct {
		name   string
		config types.Object
		want   types.Object
	}{
		{
			name:   "empty object disables and clears prior settings",
			config: object(types.BoolNull(), types.StringNull(), types.StringNull()),
			want:   disabled,
		},
		{name: "explicit false clears prior settings", config: disabled, want: disabled},
		{
			name:   "explicit empty setting is retained while omitted sibling is cleared",
			config: object(types.BoolValue(false), types.StringValue(""), types.StringNull()),
			want:   object(types.BoolValue(false), types.StringValue(""), types.StringNull()),
		},
		{
			name:   "default false retains explicit empty setting and clears omitted sibling",
			config: object(types.BoolNull(), types.StringValue(""), types.StringNull()),
			want:   object(types.BoolValue(false), types.StringValue(""), types.StringNull()),
		},
		{
			name:   "explicit setting is retained while omitted sibling is cleared",
			config: object(types.BoolValue(false), types.StringValue("configured"), types.StringNull()),
			want:   object(types.BoolValue(false), types.StringValue("configured"), types.StringNull()),
		},
		{
			name:   "unknown setting is retained while omitted sibling is cleared",
			config: object(types.BoolValue(false), types.StringUnknown(), types.StringNull()),
			want:   object(types.BoolValue(false), types.StringUnknown(), types.StringNull()),
		},
		{
			name:   "default false retains unknown setting and clears omitted sibling",
			config: object(types.BoolNull(), types.StringUnknown(), types.StringNull()),
			want:   object(types.BoolValue(false), types.StringUnknown(), types.StringNull()),
		},
		{
			name:   "all explicit settings are retained",
			config: object(types.BoolValue(false), types.StringValue("configured"), types.StringValue("configured description")),
			want:   object(types.BoolValue(false), types.StringValue("configured"), types.StringValue("configured description")),
		},
		{
			name:   "enabled object retains planned settings",
			config: object(types.BoolValue(true), types.StringNull(), types.StringNull()),
			want:   previous,
		},
		{
			name:   "unknown enabled retains planned settings",
			config: object(types.BoolUnknown(), types.StringNull(), types.StringNull()),
			want:   previous,
		},
		{name: "unknown object retains planned settings", config: types.ObjectUnknown(attributeTypes), want: previous},
		{name: "omitted object retains planned settings", config: types.ObjectNull(attributeTypes), want: previous},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := &planmodifier.ObjectResponse{PlanValue: previous}
			UseConfiguredDisabledObject("enabled").PlanModifyObject(context.Background(), planmodifier.ObjectRequest{
				ConfigValue: test.config,
				PlanValue:   previous,
			}, response)
			if response.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", response.Diagnostics)
			}
			if !response.PlanValue.Equal(test.want) {
				t.Fatalf("unexpected plan value: got %#v, want %#v", response.PlanValue, test.want)
			}
		})
	}
}

func TestUseNonNullStateForUnknownInt64(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct {
		name                string
		config, plan, state types.Int64
		want                types.Int64
	}{
		{
			name:   "new omitted integer remains unknown",
			config: types.Int64Null(),
			plan:   types.Int64Unknown(),
			state:  types.Int64Null(),
			want:   types.Int64Unknown(),
		},
		{
			name:   "prior integer is retained",
			config: types.Int64Null(),
			plan:   types.Int64Unknown(),
			state:  types.Int64Value(10),
			want:   types.Int64Value(10),
		},
		{
			name:   "configured integer is retained",
			config: types.Int64Value(5),
			plan:   types.Int64Value(5),
			state:  types.Int64Null(),
			want:   types.Int64Value(5),
		},
		{
			name:   "unknown configuration remains unknown",
			config: types.Int64Unknown(),
			plan:   types.Int64Unknown(),
			state:  types.Int64Value(10),
			want:   types.Int64Unknown(),
		},
		{
			name:   "known null plan is retained",
			config: types.Int64Null(),
			plan:   types.Int64Null(),
			state:  types.Int64Value(10),
			want:   types.Int64Null(),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := &planmodifier.Int64Response{PlanValue: test.plan}
			UseNonNullStateForUnknownInt64().PlanModifyInt64(ctx, planmodifier.Int64Request{
				ConfigValue: test.config,
				PlanValue:   test.plan,
				StateValue:  test.state,
			}, response)
			if !response.PlanValue.Equal(test.want) {
				t.Fatalf("got %v, want %v", response.PlanValue, test.want)
			}
		})
	}
}
