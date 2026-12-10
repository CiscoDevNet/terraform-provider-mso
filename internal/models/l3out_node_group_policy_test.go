package models

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestNodeGroupPoliciesRejectMalformedNDOFields(t *testing.T) {
	tests := []struct {
		name     string
		object   map[string]any
		expected string
	}{
		{"invalid collection", map[string]any{"nodeGroups": "invalid"}, `NDO field "nodeGroups"`},
		{"invalid group", map[string]any{"nodeGroups": []any{42}}, "nodeGroups[0] has unexpected type"},
		{"missing name", map[string]any{"nodeGroups": []any{map[string]any{}}}, `"name"`},
		{
			"duplicate names",
			map[string]any{"nodeGroups": []any{map[string]any{"name": "edge"}, map[string]any{"name": "edge"}}},
			"duplicate name",
		},
		{
			"invalid authentication",
			map[string]any{"nodeGroups": []any{map[string]any{
				"name": "edge", "bfdMultiHop": map[string]any{"authEnabled": "true"},
			}}},
			`NDO field "authEnabled"`,
		},
		{
			"fractional key ID",
			map[string]any{"nodeGroups": []any{map[string]any{
				"name": "edge", "bfdMultiHop": map[string]any{"keyID": 1.5},
			}}},
			"must be a whole number",
		},
		{
			"invalid key reference",
			map[string]any{"nodeGroups": []any{map[string]any{
				"name": "edge", "bfdMultiHop": map[string]any{"key": map[string]any{"ref": 42}},
			}}},
			`NDO field "ref"`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var groups NodeGroupPoliciesModel
			var diagnostics diag.Diagnostics
			err := groups.SetFromNDOObject(context.Background(), test.object, nil, &diagnostics)
			if err == nil || !strings.Contains(err.Error(), test.expected) {
				t.Fatalf("expected error containing %q, got %v", test.expected, err)
			}
		})
	}
}

func TestNodeGroupPoliciesPatchOrderingPreservesUnmanagedChildren(t *testing.T) {
	existing := map[string]any{"nodeGroups": []any{
		map[string]any{"name": "remove-first"},
		map[string]any{"name": "keep", "description": "before", "bgpPeers": []any{map[string]any{"peer": "unmanaged"}}},
		map[string]any{"name": "remove-last"},
	}}
	policy := NodeGroupPolicyModel{
		Description:           types.StringValue("after"),
		NodeRoutingPolicyUUID: types.StringNull(),
		TargetDSCP:            types.StringNull(),
		BFDMultiHop:           types.ObjectNull(nodeGroupBFDMultiHopTypes),
	}
	newPolicy := policy
	newPolicy.Description = types.StringValue("new group")
	policies := NodeGroupPoliciesModel{
		"keep": {NodeGroupPolicyModel: policy},
		"new":  {NodeGroupPolicyModel: newPolicy},
	}
	operations := ndoapi.NewPatchOperations(existing, "/l3outs/0")
	var diagnostics diag.Diagnostics
	err := policies.AddPatchOperations(
		context.Background(), existing, operations, "/l3outs/0", policies, nil, &diagnostics,
	)
	if err != nil || diagnostics.HasError() {
		t.Fatalf("unexpected patch failure: %v, %v", err, diagnostics)
	}
	want := []*ndoapi.PatchPayload{
		ndoapi.NewPatchPayload("replace", "/l3outs/0/nodeGroups/1/description", "after"),
		ndoapi.NewPatchPayload(
			"add",
			"/l3outs/0/nodeGroups/-",
			map[string]any{"name": "new", "description": "new group"},
		),
		ndoapi.NewRemovePatchPayload("/l3outs/0/nodeGroups/2"),
		ndoapi.NewRemovePatchPayload("/l3outs/0/nodeGroups/0"),
	}
	if got := operations.Operations(); !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected ordered patch operations:\ngot  %#v\nwant %#v", got, want)
	}
}
