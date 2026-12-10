package models

import (
	"reflect"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestL3OutStaticRouteReadUsesCanonicalKeys(t *testing.T) {
	object := map[string]any{
		"staticRoutes": []any{map[string]any{
			"prefix": "2001:DB8:1:0::/64", "fallbackPref": float64(1), "enableBFDTracking": false, "nullNextHop": false,
			"nextHops": []any{map[string]any{"nextHopIP": "2001:DB8:0::2", "preference": float64(0)}},
		}},
	}
	routes, err := l3OutRouteEntries.read(object, l3OutStaticRouteObjectType())
	if err != nil {
		t.Fatal(err)
	}
	route := routes.Elements()["2001:db8:1::/64"].(types.Object).Attributes()
	hop := route["next_hops"].(types.Map).Elements()["2001:db8::2"].(types.Object).Attributes()
	if route["prefix"] != types.StringValue("2001:db8:1::/64") ||
		hop["ip"] != types.StringValue("2001:db8::2") ||
		route["administrative_distance"] != types.Int64Value(1) ||
		hop["administrative_distance"] != types.Int64Value(0) ||
		hop["monitoring_policy_uuid"] != types.StringValue("") {
		t.Fatalf("unexpected normalized route or hop: %v / %v", route, hop)
	}
}

func TestL3OutStaticRoutesPatchKeepsOnlyOwnedChanges(t *testing.T) {
	existing := map[string]any{
		"staticRoutes": []any{
			map[string]any{
				"prefix": "192.0.2.0/24", "description": "unchanged", "fallbackPref": float64(7),
				"enableBFDTracking": true, "nullNextHop": false,
				"nextHops": []any{
					map[string]any{"nextHopIP": "198.51.100.2", "preference": float64(0)},
					map[string]any{"nextHopIP": "198.51.100.3", "preference": float64(5), "monitoringPolicyRef": "policy"},
					map[string]any{"nextHopIP": "198.51.100.4", "preference": float64(0)},
				},
			},
			map[string]any{"prefix": "203.0.113.0/24", "nullNextHop": true, "enableBFDTracking": false},
		},
	}
	routeType := l3OutStaticRouteObjectType()
	hopType := routeType.AttrTypes["next_hops"].(types.MapType).ElemType.(types.ObjectType)
	retained := l3OutNullAttributes(routeType)
	retained["next_hops"] = types.MapValueMust(hopType, map[string]attr.Value{
		"198.51.100.3": testL3OutRouteObject(hopType, map[string]attr.Value{
			"monitoring_policy_uuid": types.StringValue(""),
		}),
		"198.51.100.5": testL3OutRouteObject(hopType, nil),
	})
	config := types.MapValueMust(routeType, map[string]attr.Value{
		"192.0.2.0/24": types.ObjectValueMust(routeType.AttrTypes, retained),
		"2001:db8:1::/64": testL3OutRouteObject(routeType, map[string]attr.Value{
			"next_hop_null": types.BoolValue(true),
		}),
	})
	merged := l3OutCloneObject(existing)
	if err := l3OutRouteEntries.merge(merged, config, config); err != nil {
		t.Fatal(err)
	}
	const prefix = "/l3outTemplate/l3outs/0/nodes/0"
	operations := ndoapi.NewPatchOperations(existing, prefix)
	if err := patchL3OutWireObject(operations, prefix, existing, merged); err != nil {
		t.Fatal(err)
	}
	want := []*ndoapi.PatchPayload{
		ndoapi.NewRemovePatchPayload(prefix + "/staticRoutes/0/nextHops/1/monitoringPolicyRef"),
		ndoapi.NewPatchPayload("add", prefix+"/staticRoutes/0/nextHops/-", map[string]any{
			"nextHopIP": "198.51.100.5", "preference": int64(0),
		}),
		ndoapi.NewRemovePatchPayload(prefix + "/staticRoutes/0/nextHops/2"),
		ndoapi.NewRemovePatchPayload(prefix + "/staticRoutes/0/nextHops/0"),
		ndoapi.NewPatchPayload("add", prefix+"/staticRoutes/-", map[string]any{
			"prefix": "2001:db8:1::/64", "fallbackPref": int64(1), "enableBFDTracking": false, "nullNextHop": true,
		}),
		ndoapi.NewRemovePatchPayload(prefix + "/staticRoutes/1"),
	}
	if got := operations.Operations(); !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected patch operations: got %#v, want %#v", got, want)
	}
}

func TestL3OutStaticRoutesOmittedMapsPreserveMembership(t *testing.T) {
	existing := map[string]any{
		"staticRoutes": []any{map[string]any{
			"prefix": "192.0.2.0/24", "description": "before",
			"nextHops": []any{map[string]any{"nextHopIP": "198.51.100.2", "preference": float64(0)}},
		}},
	}
	routeType := l3OutStaticRouteObjectType()
	omitted := types.MapNull(routeType)
	merged := l3OutCloneObject(existing)
	if err := l3OutRouteEntries.merge(merged, omitted, omitted); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(merged, existing) {
		t.Fatalf("omitted static routes changed remote membership")
	}

	config := types.MapValueMust(routeType, map[string]attr.Value{
		"192.0.2.0/24": testL3OutRouteObject(routeType, map[string]attr.Value{"description": types.StringValue("")}),
	})
	if err := l3OutRouteEntries.merge(merged, config, config); err != nil {
		t.Fatal(err)
	}
	operations := ndoapi.NewPatchOperations(existing, "/nodes/0")
	if err := patchL3OutWireObject(operations, "/nodes/0", existing, merged); err != nil {
		t.Fatal(err)
	}
	want := []*ndoapi.PatchPayload{ndoapi.NewRemovePatchPayload("/nodes/0/staticRoutes/0/description")}
	if got := operations.Operations(); !reflect.DeepEqual(got, want) {
		t.Fatalf("expected only the description removal, got %#v", got)
	}
}

func TestL3OutStaticRouteKeyValidation(t *testing.T) {
	for _, test := range []struct {
		collection l3OutRouteCollection
		key        string
	}{
		{l3OutRouteEntries, "192.0.2.2/24"},
		{l3OutRouteEntries, "192.0.2.0"},
		{l3OutHopEntries, "fe80::1%eth1"},
		{l3OutHopEntries, "192.0.2.2/32"},
		{l3OutHopEntries, "2001:DB8::1"},
	} {
		if err := test.collection.validateKey(test.key); err == nil {
			t.Errorf("expected %q to reject the key %q", test.collection.wire, test.key)
		}
	}
}

func testL3OutRouteObject(objectType types.ObjectType, configured map[string]attr.Value) types.Object {
	attributes := l3OutNullAttributes(objectType)
	for name, value := range configured {
		attributes[name] = value
	}
	return types.ObjectValueMust(objectType.AttrTypes, attributes)
}
