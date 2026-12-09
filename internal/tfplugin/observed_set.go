package tfplugin

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
)

// UseStateForUnconfiguredSet retains the last observed contents when an optional
// computed collection is omitted. Omission does not grant ownership to the resource.
func UseStateForUnconfiguredSet() planmodifier.Set {
	return useStateForUnconfiguredSet{}
}

type useStateForUnconfiguredSet struct{}

func (modifier useStateForUnconfiguredSet) Description(context.Context) string {
	return "Retain the observed collection when it is omitted from configuration."
}

func (modifier useStateForUnconfiguredSet) MarkdownDescription(ctx context.Context) string {
	return modifier.Description(ctx)
}

func (modifier useStateForUnconfiguredSet) PlanModifySet(
	_ context.Context,
	request planmodifier.SetRequest,
	response *planmodifier.SetResponse,
) {
	if request.State.Raw.IsNull() || request.Plan.Raw.IsNull() ||
		!request.ConfigValue.IsNull() || !request.PlanValue.IsUnknown() ||
		request.StateValue.IsNull() || request.StateValue.IsUnknown() {
		return
	}
	response.PlanValue = request.StateValue
}
