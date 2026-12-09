package tfplugin

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestUseStateForUnconfiguredSet(t *testing.T) {
	empty := types.SetValueMust(types.StringType, nil)
	known := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("observed")})
	null := types.SetNull(types.StringType)
	unknown := types.SetUnknown(types.StringType)
	resourceType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}
	resource := tftypes.NewValue(resourceType, map[string]tftypes.Value{})
	absent := tftypes.NewValue(resourceType, nil)

	for _, test := range []struct {
		name     string
		config   types.Set
		plan     types.Set
		state    types.Set
		planRaw  tftypes.Value
		priorRaw tftypes.Value
		want     types.Set
	}{
		{name: "omitted", config: null, plan: unknown, state: known, planRaw: resource, priorRaw: resource, want: known},
		{name: "explicit empty", config: empty, plan: empty, state: known, planRaw: resource, priorRaw: resource, want: empty},
		{name: "expression", config: unknown, plan: unknown, state: known, planRaw: resource, priorRaw: resource, want: unknown},
		{name: "unknown prior", config: null, plan: unknown, state: unknown, planRaw: resource, priorRaw: resource, want: unknown},
		{name: "create", config: null, plan: unknown, state: known, planRaw: resource, priorRaw: absent, want: unknown},
		{name: "delete", config: null, plan: null, state: known, planRaw: absent, priorRaw: resource, want: null},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := planmodifier.SetResponse{PlanValue: test.plan}
			UseStateForUnconfiguredSet().PlanModifySet(t.Context(), planmodifier.SetRequest{
				ConfigValue: test.config,
				PlanValue:   test.plan,
				StateValue:  test.state,
				Plan:        tfsdk.Plan{Raw: test.planRaw},
				State:       tfsdk.State{Raw: test.priorRaw},
			}, &response)
			if !response.PlanValue.Equal(test.want) {
				t.Fatalf("plan = %v, want %v", response.PlanValue, test.want)
			}
		})
	}
}
