package models

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestInterfaceGroupPoliciesAddPatchOperationsRemovesSeveralGroups(t *testing.T) {
	existing := map[string]any{
		"interfaceGroups": []any{
			map[string]any{"name": "remove-first"},
			map[string]any{"name": "keep", "description": "before"},
			map[string]any{"name": "remove-second"},
			map[string]any{"name": "remove-third"},
		},
	}
	policy := InterfaceGroupPolicyModel{
		Description:                types.StringValue("after"),
		InterfaceRoutingPolicyUUID: types.StringNull(),
		CustomQoSPolicyUUID:        types.StringNull(),
		QoSPriority:                types.StringNull(),
		NetFlowMonitorUUIDs:        types.MapNull(types.StringType),
		BFD:                        types.ObjectNull(interfaceGroupBFDTypes),
		BFDMultiHop:                types.ObjectNull(interfaceGroupBFDTypes),
		OSPF:                       types.ObjectNull(interfaceGroupOSPFTypes),
	}
	policies := InterfaceGroupPoliciesModel{"keep": policy}
	operations := ndoapi.NewPatchOperations(existing, "/l3outs/0")
	var diagnostics diag.Diagnostics
	if err := policies.AddPatchOperations(
		context.Background(),
		existing,
		operations,
		"/l3outs/0",
		policies,
		nil,
		&diagnostics,
	); err != nil {
		t.Fatalf("unexpected patch error: %v", err)
	}
	if diagnostics.HasError() {
		t.Fatalf("unexpected patch diagnostics: %v", diagnostics)
	}
	want := []*ndoapi.PatchPayload{
		ndoapi.NewPatchPayload("replace", "/l3outs/0/interfaceGroups/1/description", "after"),
		ndoapi.NewRemovePatchPayload("/l3outs/0/interfaceGroups/3"),
		ndoapi.NewRemovePatchPayload("/l3outs/0/interfaceGroups/2"),
		ndoapi.NewRemovePatchPayload("/l3outs/0/interfaceGroups/0"),
	}
	if got := operations.Operations(); !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected patch operations:\ngot  %#v\nwant %#v", got, want)
	}
}

func TestInterfaceGroupPoliciesAddPatchOperationsAppendsBeforeRemovals(t *testing.T) {
	existing := map[string]any{
		"interfaceGroups": []any{
			map[string]any{"name": "remove-first"},
			map[string]any{"name": "keep", "description": "before"},
			map[string]any{"name": "remove-last"},
		},
	}
	policy := InterfaceGroupPolicyModel{
		Description:                types.StringValue("after"),
		InterfaceRoutingPolicyUUID: types.StringNull(),
		CustomQoSPolicyUUID:        types.StringNull(),
		QoSPriority:                types.StringNull(),
		NetFlowMonitorUUIDs:        types.MapNull(types.StringType),
		BFD:                        types.ObjectNull(interfaceGroupBFDTypes),
		BFDMultiHop:                types.ObjectNull(interfaceGroupBFDTypes),
		OSPF:                       types.ObjectNull(interfaceGroupOSPFTypes),
	}
	newAPolicy := policy
	newAPolicy.Description = types.StringValue("new a")
	newZPolicy := policy
	newZPolicy.Description = types.StringValue("new z")
	policies := InterfaceGroupPoliciesModel{
		"new-z": newZPolicy,
		"keep":  policy,
		"new-a": newAPolicy,
	}
	operations := ndoapi.NewPatchOperations(existing, "/l3outs/0")
	var diagnostics diag.Diagnostics
	if err := policies.AddPatchOperations(
		context.Background(),
		existing,
		operations,
		"/l3outs/0",
		policies,
		nil,
		&diagnostics,
	); err != nil {
		t.Fatalf("unexpected patch error: %v", err)
	}
	if diagnostics.HasError() {
		t.Fatalf("unexpected patch diagnostics: %v", diagnostics)
	}
	want := []*ndoapi.PatchPayload{
		ndoapi.NewPatchPayload("replace", "/l3outs/0/interfaceGroups/1/description", "after"),
		ndoapi.NewPatchPayload(
			"add",
			"/l3outs/0/interfaceGroups/-",
			map[string]any{"name": "new-a", "description": "new a"},
		),
		ndoapi.NewPatchPayload(
			"add",
			"/l3outs/0/interfaceGroups/-",
			map[string]any{"name": "new-z", "description": "new z"},
		),
		ndoapi.NewRemovePatchPayload("/l3outs/0/interfaceGroups/2"),
		ndoapi.NewRemovePatchPayload("/l3outs/0/interfaceGroups/0"),
	}
	if got := operations.Operations(); !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected patch operations:\ngot  %#v\nwant %#v", got, want)
	}
}

func TestInterfaceGroupPoliciesSetFromNDOObjectRejectsMalformedFields(t *testing.T) {
	tests := []struct {
		name     string
		object   map[string]any
		expected string
	}{
		{"collection type", map[string]any{"interfaceGroups": "invalid"}, "interfaceGroups"},
		{"entry type", map[string]any{"interfaceGroups": []any{"invalid"}}, "unexpected type"},
		{"missing name", map[string]any{"interfaceGroups": []any{map[string]any{}}}, "name"},
		{
			"duplicate names",
			map[string]any{"interfaceGroups": []any{map[string]any{"name": "edge"}, map[string]any{"name": "edge"}}},
			"duplicate name",
		},
		{
			"monitor type",
			map[string]any{"interfaceGroups": []any{map[string]any{"name": "edge", "netFlowMonitorRefs": "invalid"}}},
			"netFlowMonitorRefs",
		},
		{
			"BFD key ID",
			map[string]any{
				"interfaceGroups": []any{
					map[string]any{
						"name": "edge",
						"bfd":  map[string]any{"enabled": true, "authEnabled": true, "keyID": "invalid"},
					},
				},
			},
			"keyID",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var policies InterfaceGroupPoliciesModel
			var diagnostics diag.Diagnostics
			err := policies.SetFromNDOObject(context.Background(), test.object, nil, &diagnostics)
			if err == nil || !strings.Contains(err.Error(), test.expected) {
				t.Fatalf("SetFromNDOObject() error = %v, want containing %q", err, test.expected)
			}
		})
	}
}

func TestInterfaceGroupProtocolPatchPreservesUnchangedNumericFields(t *testing.T) {
	for _, configuredKeyID := range []bool{true, false} {
		t.Run(fmt.Sprintf("configured_key_id_%t", configuredKeyID), func(t *testing.T) {
			existing := map[string]any{
				"bfd": map[string]any{
					"enabled":     true,
					"authEnabled": true,
					"keyID":       float64(20),
					"key":         map[string]any{"ref": "opaque-reference"},
				},
			}
			desired := map[string]any{"enabled": true, "authEnabled": true}
			if configuredKeyID {
				desired["keyID"] = int64(20)
			}
			attributes := map[string]attr.Type{"key": types.StringType}
			configuration := types.ObjectValueMust(attributes, map[string]attr.Value{"key": types.StringNull()})
			previous := types.ObjectValueMust(attributes, map[string]attr.Value{"key": types.StringValue("secret")})
			operations := ndoapi.NewPatchOperations(existing, "/l3out")
			err := setInterfaceGroupProtocolPatch(
				operations,
				existing,
				"bfd",
				desired,
				configuration,
				previous,
				func(map[string]any) bool { return true },
			)
			if err != nil {
				t.Fatal(err)
			}
			if len(operations.Operations()) != 0 {
				t.Fatalf("unchanged key ID generated patch: %#v", operations.Operations())
			}
		})
	}
}
