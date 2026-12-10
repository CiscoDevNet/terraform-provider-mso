package models

import (
	"reflect"
	"strings"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestL3OutEmptyPTPPlansClearedState(t *testing.T) {
	nodeType := l3OutNodeObjectType().(types.ObjectType)
	ifaceType := nodeType.AttrTypes["routed_interfaces"].(types.MapType).ElemType.(types.ObjectType)
	ptpType := ifaceType.AttrTypes["ptp"].(types.ObjectType)
	cleared := types.ObjectValueMust(ptpType.AttrTypes, l3OutNullAttributes(ptpType))
	previous := cleared.Attributes()
	previous["mode"] = types.StringValue("unicast_master")
	previous["user_profile_uuid"] = types.StringValue("cbbd4995-0a6a-4a2d-b1c7-9187e01a9721")
	state := types.ObjectValueMust(ptpType.AttrTypes, previous)
	request := planmodifier.ObjectRequest{ConfigValue: cleared, PlanValue: state, StateValue: state}
	response := planmodifier.ObjectResponse{PlanValue: state}
	attribute := l3OutPTPField().resource.(schema.SingleNestedAttribute)
	for _, modifier := range attribute.PlanModifiers {
		modifier.PlanModifyObject(t.Context(), request, &response)
	}
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", response.Diagnostics)
	}
	computed := response.PlanValue.Attributes()
	if !computed["mode"].IsNull() || !computed["source_address"].IsNull() ||
		!computed["user_profile_uuid"].Equal(types.StringValue("")) ||
		!computed["unicast_destinations"].Equal(l3OutStringList(nil)) {
		t.Fatalf("expected the cleared PTP state, got %v", response.PlanValue)
	}
}

func TestL3OutNodesClearRemovesModeledStaticRoutes(t *testing.T) {
	existing := map[string]any{
		"nodes": []any{map[string]any{
			"podID": "1", "nodeID": "101",
			"staticRoutes": []any{map[string]any{"prefix": "192.0.2.0/24"}},
		}},
		"interfaces": []any{map[string]any{
			"podID": "1", "nodeID": "101", "pathType": "port", "path": "eth1/1",
		}},
	}
	resolved := resolveL3OutNodesTestObject(t, existing)
	nodeType := l3OutNodeObjectType().(types.ObjectType)
	empty := types.MapValueMust(nodeType, nil)
	operations := ndoapi.NewPatchOperations(existing, resolved.PatchPath())
	var diagnostics diag.Diagnostics
	addTestL3OutNodePatchOperations(t, operations, resolved, empty, empty, nil, &diagnostics)
	if diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diagnostics)
	}

	prefix := resolved.PatchPath()
	want := []*ndoapi.PatchPayload{
		ndoapi.NewRemovePatchPayload(prefix + "/interfaces/0"),
		ndoapi.NewRemovePatchPayload(prefix + "/nodes/0"),
	}
	if got := operations.Operations(); !reflect.DeepEqual(got, want) {
		t.Fatalf("expected interface removal before the node, got %#v", got)
	}
}

func TestL3OutNodesRejectsRemovalOfRetainedVPCSideB(t *testing.T) {
	existing := map[string]any{
		"nodes": []any{
			map[string]any{"podID": "1", "nodeID": "101"},
			map[string]any{"podID": "1", "nodeID": "102"},
		},
		"sviInterfaces": []any{map[string]any{
			"pathType": "vpc", "pathRef": "e1f446f6-58d6-4d9d-98a8-88c08d0ad121",
			"encap": map[string]any{"encapType": "vlan", "value": float64(200)},
		}},
	}
	resolved := resolveL3OutNodesTestObject(t, existing)
	nodeType := l3OutNodeObjectType().(types.ObjectType)
	keepSideA := types.MapValueMust(nodeType, map[string]attr.Value{
		"1/101": types.ObjectValueMust(nodeType.AttrTypes, l3OutNullAttributes(nodeType)),
	})
	resolver := func(ndoapi.SitePolicyType, string) (SitePortChannelInterfaceModel, error) {
		return SitePortChannelInterfaceModel{PodID: 1, NodeID: 101, PeerNodeID: 102}, nil
	}
	operations := ndoapi.NewPatchOperations(existing, resolved.PatchPath())
	var diagnostics diag.Diagnostics
	addTestL3OutNodePatchOperations(t, operations, resolved, keepSideA, keepSideA, resolver, &diagnostics)
	if !diagnostics.HasError() || !strings.Contains(diagnostics.Errors()[0].Detail(), `Node "1/102"`) {
		t.Fatalf("expected a diagnostic naming the retained VPC side B node, got %v", diagnostics)
	}
	if got := operations.Operations(); len(got) != 0 {
		t.Fatalf("expected no PATCH operations for a referenced node, got %#v", got)
	}
}

func TestL3OutNodesRoundTripNestedEncapsulation(t *testing.T) {
	nodeType := l3OutNodeObjectType().(types.ObjectType)
	ifaceType := nodeType.AttrTypes["floating_svi_interfaces"].(types.MapType).ElemType.(types.ObjectType)
	encapType := ifaceType.AttrTypes["encapsulation"].(types.ObjectType)
	iface := l3OutWireInterface{
		node: l3OutNodeKey{Pod: 1, Node: 101},
		key:  l3OutInterfaceKey{PathType: "anchorNode", EncapType: "vlan", EncapValue: 200},
	}
	current := map[string]any{
		"encap": map[string]any{"encapType": "vlan", "value": float64(200)},
		"svi":   map[string]any{"encapScope": "vrf", "mode": "trunk", "autostate": "enabled"},
	}
	encapConfig := l3OutNullAttributes(encapType)
	encapConfig["mode"] = types.StringValue("trunk_native")
	encapPlan := l3OutNullAttributes(encapType)
	encapPlan["mode"] = types.StringValue("trunk_native")
	encapPlan["scope"] = types.StringValue("local")
	config := l3OutNullAttributes(ifaceType)
	config["encapsulation"] = types.ObjectValueMust(encapType.AttrTypes, encapConfig)
	plan := l3OutNullAttributes(ifaceType)
	plan["encapsulation"] = types.ObjectValueMust(encapType.AttrTypes, encapPlan)
	collection := l3OutInterfaceCollection{wire: l3OutFloatingSVIInterfaces, terraform: "floating_svi_interfaces"}
	payload, err := collection.ToPayload(iface, current, plan, config, types.Map{})
	if err != nil {
		t.Fatalf("apply encapsulation settings: %v", err)
	}
	iface.value = payload
	wantSVI := map[string]any{"encapScope": "vrf", "mode": "access8021p", "autostate": "enabled"}
	if got := iface.value["svi"]; !reflect.DeepEqual(got, wantSVI) {
		t.Fatalf("expected translated mode with omitted settings preserved, got %#v", got)
	}
	if !reflect.DeepEqual(iface.value["encap"], current["encap"]) {
		t.Fatalf("expected encapsulation identity unchanged, got %#v", iface.value["encap"])
	}

	observed, err := collection.SetFromNDOObject(ifaceType, iface, nil)
	if err != nil {
		t.Fatalf("read encapsulation settings: %v", err)
	}
	wantEncap := types.ObjectValueMust(encapType.AttrTypes, map[string]attr.Value{
		"mode": types.StringValue("trunk_native"), "scope": types.StringValue("vrf"),
		"type": types.StringValue("vlan"), "value": types.Int64Value(200),
	})
	if got := observed.Attributes()["encapsulation"]; !got.Equal(wantEncap) {
		t.Fatalf("expected computed and configurable encapsulation fields in state, got %v", got)
	}
	if got := observed.Attributes()["auto_state"]; got != types.BoolValue(true) {
		t.Fatalf("expected auto_state to remain enabled, got %v", got)
	}
}

func TestL3OutNodesPatchVPCSideBSecondaryIPFlags(t *testing.T) {
	const sideAAddress = "192.0.2.11/29"
	const sideBAddress = "2001:db8::11/64"
	const vpc = "e1f446f6-58d6-4d9d-98a8-88c08d0ad121"
	const key = "vpc." + vpc + ".vlan200"
	existing := map[string]any{
		"nodes": []any{
			map[string]any{"podID": "1", "nodeID": "101"},
			map[string]any{"podID": "1", "nodeID": "102"},
		},
		"sviInterfaces": []any{map[string]any{
			"pathType": "vpc", "pathRef": vpc,
			"encap": map[string]any{"encapType": "vlan", "value": float64(200)},
			"addresses": map[string]any{
				"primaryV4": "192.0.2.9/29",
				"secondary": []any{map[string]any{"address": sideAAddress}},
			},
			"sideBAddresses": map[string]any{
				"primaryV6": "2001:db8::10/64",
				"secondary": []any{map[string]any{
					"address": sideBAddress, "dhcpRelay": false, "v6RAPrefix": false, "ipV6DAD": "enabled",
				}},
			},
		}},
	}
	resolver := func(ndoapi.SitePolicyType, string) (SitePortChannelInterfaceModel, error) {
		return SitePortChannelInterfaceModel{PodID: 1, NodeID: 101, PeerNodeID: 102}, nil
	}
	var diagnostics diag.Diagnostics
	observed := readTestL3OutNodes(t, existing, resolver, &diagnostics)
	if diagnostics.HasError() {
		t.Fatalf("unexpected read diagnostics: %v", diagnostics)
	}
	readNode := observed.Elements()["1/101"].(types.Object)
	readSVI := readNode.Attributes()["svi_interfaces"].(types.Map).Elements()[key].(types.Object)
	readSideB := readSVI.Attributes()["side_b"].(types.Object)
	readSecondary := readSideB.Attributes()["secondary_ips"].(types.Map).Elements()[sideBAddress].(types.Object)
	if readSecondary.Attributes()["address"] != types.StringValue(sideBAddress) ||
		readSecondary.Attributes()["ipv6_dad"] != types.BoolValue(true) {
		t.Fatalf("unexpected secondary IP address or DAD value: %v", readSecondary)
	}

	nodeType := l3OutNodeObjectType().(types.ObjectType)
	sviType := nodeType.AttrTypes["svi_interfaces"].(types.MapType).ElemType.(types.ObjectType)
	sideBType := sviType.AttrTypes["side_b"].(types.ObjectType)
	secondaryType := sideBType.AttrTypes["secondary_ips"].(types.MapType).ElemType.(types.ObjectType)
	flags := l3OutNullAttributes(secondaryType)
	flags["dhcp_relay"] = types.BoolValue(true)
	flags["nd_ra_prefix"] = types.BoolValue(true)
	flags["ipv6_dad"] = types.BoolValue(false)
	sideB := l3OutNullAttributes(sideBType)
	sideB["secondary_ips"] = types.MapValueMust(secondaryType, map[string]attr.Value{
		sideBAddress: types.ObjectValueMust(secondaryType.AttrTypes, flags),
	})
	svi := l3OutNullAttributes(sviType)
	svi["side_b"] = types.ObjectValueMust(sideBType.AttrTypes, sideB)
	node := l3OutNullAttributes(nodeType)
	node["svi_interfaces"] = types.MapValueMust(sviType, map[string]attr.Value{
		key: types.ObjectValueMust(sviType.AttrTypes, svi),
	})
	config := types.MapValueMust(nodeType, map[string]attr.Value{
		"1/101": types.ObjectValueMust(nodeType.AttrTypes, node),
		"1/102": types.ObjectValueMust(nodeType.AttrTypes, l3OutNullAttributes(nodeType)),
	})
	resolved := resolveL3OutNodesTestObject(t, existing)
	operations := ndoapi.NewPatchOperations(existing, resolved.PatchPath())
	addTestL3OutNodePatchOperations(t, operations, resolved, config, config, resolver, &diagnostics)
	if diagnostics.HasError() {
		t.Fatalf("unexpected patch diagnostics: %v", diagnostics)
	}
	path := resolved.PatchPath() + "/sviInterfaces/0/sideBAddresses/secondary/0"
	want := []*ndoapi.PatchPayload{
		ndoapi.NewPatchPayload("replace", path+"/dhcpRelay", true),
		ndoapi.NewPatchPayload("replace", path+"/ipV6DAD", "disabled"),
		ndoapi.NewPatchPayload("replace", path+"/v6RAPrefix", true),
	}
	if got := operations.Operations(); !reflect.DeepEqual(got, want) {
		t.Fatalf("expected only side B secondary flag updates, got %#v", got)
	}
}

func TestL3OutNodesFloatingPathsReadAndClearVMM(t *testing.T) {
	existing := map[string]any{
		"nodes": []any{map[string]any{"podID": "1", "nodeID": "101"}},
		"floatingSviInterfaces": []any{map[string]any{
			"podID": "1", "nodeID": "101", "pathType": "anchorNode",
			"encap": map[string]any{"encapType": "vlan", "value": float64(300)},
			"svi": map[string]any{"floatingPathAttributes": []any{
				map[string]any{
					"domainType": "physicalDomain", "domain": "uni/phys-external", "primaryAddressV4": "192.0.2.1/24",
					"secondaryAddresses": []any{map[string]any{"address": "192.0.2.10/24", "dhcpRelay": true}},
				},
				map[string]any{"domainType": "vmmDomain", "domain": "uni/vmmp-VMware/dom-apps", "forgedTransmit": "enabled"},
			}},
		}},
	}
	var diagnostics diag.Diagnostics
	state := readTestL3OutNodes(t, existing, nil, &diagnostics)
	if diagnostics.HasError() {
		t.Fatalf("unexpected read diagnostics: %v", diagnostics)
	}
	readNode := state.Elements()["1/101"].(types.Object)
	readIface := readNode.Attributes()["floating_svi_interfaces"].(types.Map).Elements()["vlan300"].(types.Object)
	readPaths := readIface.Attributes()["path_attributes"].(types.Object).Attributes()
	readVMM := readPaths["vmm"].(types.Object).Attributes()["vmware"].(types.Map)
	readDomain := readVMM.Elements()["apps"].(types.Object).Attributes()
	readPhysical := readPaths["physical"].(types.Map).Elements()["external"].(types.Object).Attributes()
	address := readPhysical["secondary_ips"].(types.Map).Elements()["192.0.2.10/24"].(types.Object).Attributes()["address"]
	if readDomain["domain_provider"] != types.StringValue("vmware") ||
		readDomain["forged_transmit"] != types.BoolValue(true) || address != types.StringValue("192.0.2.10/24") ||
		readIface.Attributes()["path_type"] != types.StringValue("anchorNode") {
		t.Fatalf("unexpected normalized floating SVI attributes: %v", readIface)
	}

	nodeType := state.ElementType(t.Context()).(types.ObjectType)
	ifaceType := nodeType.AttrTypes["floating_svi_interfaces"].(types.MapType).ElemType.(types.ObjectType)
	pathType := ifaceType.AttrTypes["path_attributes"].(types.ObjectType)
	domainType := pathType.AttrTypes["physical"].(types.MapType).ElemType.(types.ObjectType)
	domain := l3OutNullAttributes(domainType)
	domain["ipv4_address"] = types.StringValue("192.0.2.1/24")
	paths := l3OutNullAttributes(pathType)
	paths["physical"] = types.MapValueMust(domainType, map[string]attr.Value{
		"external": types.ObjectValueMust(domainType.AttrTypes, domain),
	})
	iface := l3OutNullAttributes(ifaceType)
	iface["path_attributes"] = types.ObjectValueMust(pathType.AttrTypes, paths)
	node := l3OutNullAttributes(nodeType)
	node["floating_svi_interfaces"] = types.MapValueMust(ifaceType, map[string]attr.Value{
		"vlan300": types.ObjectValueMust(ifaceType.AttrTypes, iface),
	})
	config := types.MapValueMust(nodeType, map[string]attr.Value{
		"1/101": types.ObjectValueMust(nodeType.AttrTypes, node),
	})
	resolved := resolveL3OutNodesTestObject(t, existing)
	operations := ndoapi.NewPatchOperations(existing, resolved.PatchPath())
	addTestL3OutNodePatchOperations(t, operations, resolved, config, config, nil, &diagnostics)
	if diagnostics.HasError() {
		t.Fatalf("unexpected patch diagnostics: %v", diagnostics)
	}
	want := []*ndoapi.PatchPayload{
		ndoapi.NewRemovePatchPayload(resolved.PatchPath() + "/floatingSviInterfaces/0/svi/floatingPathAttributes/1"),
	}
	if got := operations.Operations(); !reflect.DeepEqual(got, want) {
		t.Fatalf("expected only the VMM domain removal, got %#v", got)
	}
}

func resolveL3OutNodesTestObject(t *testing.T, object map[string]any) ndoapi.ResolvedObject {
	t.Helper()
	object["uuid"] = "example"
	resolved, found, err := NewL3OutPath("example", "").ResolveObjectFromResponse(map[string]any{
		"l3outTemplate": map[string]any{"l3outs": []any{object}},
	})
	if err != nil || !found {
		t.Fatalf("resolve L3Out: found=%v err=%v", found, err)
	}
	return resolved
}

func readTestL3OutNodes(
	t *testing.T, object map[string]any, resolve L3OutPortChannelInterfaceResolver, diagnostics *diag.Diagnostics,
) types.Map {
	t.Helper()
	var nodes L3OutNodesModel
	if err := nodes.SetFromNDOObject(object, types.Map{}, resolve, diagnostics); err != nil {
		t.Fatalf("read L3Out nodes: %v", err)
	}
	return nodes.TerraformValue(t.Context(), diagnostics)
}

func addTestL3OutNodePatchOperations(
	t *testing.T, operations *ndoapi.PatchOperations, resolved ndoapi.ResolvedObject, plan, configuration types.Map,
	resolve L3OutPortChannelInterfaceResolver, diagnostics *diag.Diagnostics,
) {
	t.Helper()
	nodes, configured := L3OutNodesFromTerraform(t.Context(), plan, configuration, diagnostics)
	if diagnostics.HasError() {
		return
	}
	nodes.AddPatchOperations(operations, resolved, configured, types.Map{}, resolve, diagnostics)
}
