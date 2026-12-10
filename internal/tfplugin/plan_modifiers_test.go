package tfplugin

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestUseConfiguredEmptyObject(t *testing.T) {
	attributeTypes := map[string]attr.Type{
		"profile": types.StringType,
		"source":  types.StringType,
	}
	object := func(profile, source types.String) types.Object {
		return types.ObjectValueMust(attributeTypes, map[string]attr.Value{"profile": profile, "source": source})
	}
	omitted := types.ObjectNull(attributeTypes)
	unknown := types.ObjectUnknown(attributeTypes)
	empty := object(types.StringNull(), types.StringNull())
	cleared := object(types.StringValue(""), types.StringNull())
	prior := object(types.StringValue("prior"), types.StringValue("192.0.2.1"))
	modifier := UseConfiguredEmptyObject(map[string]attr.Value{"profile": types.StringValue("")})

	for _, test := range []struct {
		name               string
		config, plan, want types.Object
	}{
		{name: "clears a known plan", config: empty, plan: prior, want: cleared},
		{name: "resolves an unknown plan", config: empty, plan: unknown, want: cleared},
		{name: "leaves a null plan", config: empty, plan: omitted, want: omitted},
		{name: "leaves omitted configuration", config: omitted, plan: prior, want: prior},
		{name: "leaves unknown configuration", config: unknown, plan: prior, want: prior},
		{name: "leaves an unknown child", config: object(types.StringUnknown(), types.StringNull()), plan: prior, want: prior},
		{name: "leaves a configured empty string", config: cleared, plan: prior, want: prior},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := &planmodifier.ObjectResponse{PlanValue: test.plan}
			modifier.PlanModifyObject(t.Context(), planmodifier.ObjectRequest{
				ConfigValue: test.config,
				PlanValue:   test.plan,
			}, response)
			if response.Diagnostics.HasError() || !response.PlanValue.Equal(test.want) {
				t.Fatalf("got plan %v and diagnostics %v, want plan %v", response.PlanValue, response.Diagnostics, test.want)
			}
		})
	}
}

func TestEmptyOmittedMapsInConfiguredObject(t *testing.T) {
	mapType := types.MapType{ElemType: types.StringType}
	groupTypes := map[string]attr.Type{"first": mapType, "second": mapType}
	attributeTypes := map[string]attr.Type{
		"direct": mapType,
		"group":  types.ObjectType{AttrTypes: groupTypes},
		"label":  types.StringType,
	}
	group := func(first, second types.Map) types.Object {
		return types.ObjectValueMust(groupTypes, map[string]attr.Value{"first": first, "second": second})
	}
	object := func(direct types.Map, grouped types.Object, label types.String) types.Object {
		return types.ObjectValueMust(attributeTypes, map[string]attr.Value{
			"direct": direct, "group": grouped, "label": label,
		})
	}
	omitted := types.ObjectNull(attributeTypes)
	unknown := types.ObjectUnknown(attributeTypes)
	nullGroup := types.ObjectNull(groupTypes)
	unknownGroup := types.ObjectUnknown(groupTypes)
	nullMap := types.MapNull(types.StringType)
	unknownMap := types.MapUnknown(types.StringType)
	emptyMap := types.MapValueMust(types.StringType, nil)
	fullMap := types.MapValueMust(types.StringType, map[string]attr.Value{"a": types.StringValue("b")})
	priorLabel := types.StringValue("prior")
	prior := object(fullMap, group(fullMap, fullMap), priorLabel)
	emptyConfig := object(nullMap, nullGroup, types.StringNull())
	modifier := EmptyOmittedMapsInConfiguredObject()

	for _, test := range []struct {
		name               string
		config, plan, want types.Object
	}{
		{name: "leaves omitted configuration", config: omitted, plan: prior, want: prior},
		{name: "leaves unknown configuration", config: unknown, plan: prior, want: prior},
		{name: "leaves a null plan", config: emptyConfig, plan: omitted, want: omitted},
		{name: "leaves an unknown plan", config: emptyConfig, plan: unknown, want: unknown},
		{
			name:   "clears omitted maps in a configured object and group",
			config: emptyConfig,
			plan:   prior,
			want:   object(emptyMap, group(emptyMap, emptyMap), priorLabel),
		},
		{
			name:   "preserves configured membership and keeps unknown direct and nested maps unknown",
			config: object(unknownMap, group(fullMap, unknownMap), priorLabel),
			plan:   prior,
			want:   object(unknownMap, group(fullMap, unknownMap), priorLabel),
		},
		{
			name:   "clears an omitted sibling in a configured group",
			config: object(fullMap, group(nullMap, fullMap), priorLabel),
			plan:   prior,
			want:   object(fullMap, group(emptyMap, fullMap), priorLabel),
		},
		{
			name:   "keeps an unknown group unknown",
			config: object(nullMap, unknownGroup, types.StringNull()),
			plan:   prior,
			want:   object(emptyMap, unknownGroup, priorLabel),
		},
		{
			name:   "defers an unknown planned group",
			config: object(nullMap, group(nullMap, fullMap), types.StringNull()),
			plan:   object(fullMap, unknownGroup, priorLabel),
			want:   object(emptyMap, unknownGroup, priorLabel),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := &planmodifier.ObjectResponse{PlanValue: test.plan}
			modifier.PlanModifyObject(t.Context(), planmodifier.ObjectRequest{
				ConfigValue: test.config,
				PlanValue:   test.plan,
			}, response)
			if response.Diagnostics.HasError() || !response.PlanValue.Equal(test.want) {
				t.Fatalf("got plan %v and diagnostics %v, want plan %v", response.PlanValue, response.Diagnostics, test.want)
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
