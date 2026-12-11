package models

import (
	"reflect"
	"strings"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestL3OutBGPPeerKey(t *testing.T) {
	tests := []struct {
		key string
		v4  string
		v6  string
	}{
		{key: "198.51.100.2", v4: "198.51.100.2"},
		{key: "2001:db8::8/64", v6: "2001:db8::8/64"},
		{key: "198.51.100.2,2001:db8::8", v4: "198.51.100.2", v6: "2001:db8::8"},
	}
	for _, test := range tests {
		t.Run(test.key, func(t *testing.T) {
			key, err := parseL3OutPeerKey(test.key)
			if err != nil || key.v4 != test.v4 || key.v6 != test.v6 || key.String() != test.key {
				t.Fatalf("unexpected peer key parsing, got %+v and %v", key, err)
			}
		})
	}
	for _, input := range []string{
		"", "198.51.100.2,", "198.51.100.2,198.51.100.3", "2001:db8::8,198.51.100.2",
		"2001:0db8::8", "2001:db8::8%eth0", "198.51.100.2/33",
	} {
		if _, err := parseL3OutPeerKey(input); err == nil {
			t.Errorf("expected %q to be rejected", input)
		}
	}
}

func TestL3OutBGPPeerValidatesOverlappingAddresses(t *testing.T) {
	peerType := l3OutBGPPeerObjectType()
	entry := types.ObjectValueMust(peerType.AttrTypes, l3OutNullAttributes(peerType))
	value, diagnostics := types.MapValueFrom(t.Context(), peerType, map[string]types.Object{
		"198.51.100.2,2001:db8::8": entry,
		"2001:db8::8":              entry,
	})
	if diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	var response validator.MapResponse
	l3OutBGPPeerKeysValidator{}.ValidateMap(t.Context(), validator.MapRequest{
		Path: path.Root("bgp_peers"), ConfigValue: value,
	}, &response)
	errors := response.Diagnostics.Errors()
	if len(errors) != 1 || !strings.Contains(errors[0].Detail(), "2001:db8::8") {
		t.Fatalf("expected one overlapping-address diagnostic, got %v", response.Diagnostics)
	}
}

func TestL3OutBGPPeerReadAuthenticationStatusOnly(t *testing.T) {
	const key = "198.51.100.2,2001:db8::8"
	observed, err := l3OutBGPPeersFromNDO(map[string]any{l3OutBGPPeersField: []any{map[string]any{
		"authEnabled":    true,
		"password":       map[string]any{"ref": "opaque-test-reference", "value": "synthetic-controller-echo"},
		"peerAddressV4":  "198.51.100.2",
		"peerAddressV6":  "2001:0db8::8",
		"localAsnConfig": "dual-as",
		"bgpControls":    map[string]any{"sendExtendedCommunity": false, "sendDomainPath": true},
	}}}, types.Map{})
	if err != nil {
		t.Fatal(err)
	}
	entry, found := observed.Elements()[key].(types.Object)
	if !found {
		t.Fatalf("canonical key %q not found", key)
	}
	attributes := entry.Attributes()
	if value := attributes["authentication_enabled"]; !value.Equal(types.BoolValue(true)) {
		t.Fatalf("unexpected authentication status %v", value)
	}
	if password := attributes["password"]; !password.IsNull() {
		t.Fatal("controller-supplied password material must never be projected into Terraform state")
	}
	field := l3OutBGPPeerSchemaFields()["authentication_enabled"]
	if resource := field.resource.(schema.BoolAttribute); !resource.Computed || resource.Optional || resource.Required {
		t.Fatal("resource authentication status must be read-only")
	}
	source := field.dataSource.(datasourceschema.BoolAttribute)
	if !source.Computed || source.Optional || source.Required {
		t.Fatal("data source authentication status must be read-only")
	}
	password := l3OutBGPPeerSchemaFields()["password"]
	resource := password.resource.(schema.StringAttribute)
	if !resource.Optional || !resource.Computed || !resource.Sensitive {
		t.Fatal("password must be an optional sensitive resource input with managed state")
	}
	if password.dataSource != nil {
		t.Fatal("the data source must not expose a password")
	}
	if value := attributes["local_asn_config"]; !value.Equal(types.StringValue("dual_as")) {
		t.Fatalf("unexpected local ASN mode %v", value)
	}
	controls := attributes["bgp_controls"].(types.Object).Attributes()
	if !controls["send_extended_community"].Equal(types.BoolValue(false)) ||
		!controls["send_domain_path"].Equal(types.BoolValue(true)) {
		t.Fatal("extended community and domain path must be read independently")
	}
}

func TestL3OutBGPPeersOnInlineNodeGroup(t *testing.T) {
	const key = "198.51.100.2"
	var diagnostics diag.Diagnostics
	var groups NodeGroupPoliciesModel
	if err := groups.SetFromNDOObject(t.Context(), map[string]any{"nodeGroups": []any{map[string]any{
		"name": "edge", "description": "inline group",
		l3OutBGPPeersField: []any{map[string]any{"peerAddressV4": key, "authEnabled": false}},
	}}}, nil, &diagnostics); err != nil {
		t.Fatal(err)
	}
	resource := groups.TerraformValue(t.Context(), &diagnostics)
	source := groups.DataSourceValue(t.Context(), &diagnostics)
	recovered := NodeGroupPoliciesFromTerraform(t.Context(), resource, &diagnostics)
	if diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	if peer := recovered["edge"].BGPPeers.Elements()[key]; peer == nil {
		t.Fatalf("missing peer %q in aggregate resource state", key)
	}
	group, ok := source.Elements()["edge"].(types.Object)
	if !ok {
		t.Fatal("missing node group in aggregate data source state")
	}
	if peers := group.Attributes()["bgp_peers"].(types.Map); peers.Elements()[key] == nil {
		t.Fatalf("missing peer %q in aggregate data source state", key)
	}
	if _, hasPeers := nodeGroupPolicyResourceAttributes()["bgp_peers"]; hasPeers {
		t.Fatal("inline peers must only be configurable on the aggregate resource")
	}
}

func TestL3OutBGPPeerControlsPreserveOmittedSettings(t *testing.T) {
	key := l3OutPeerKey{v4: "198.51.100.2"}
	objectType := l3OutBGPPeerObjectType()
	controlConfig := func(name string, values map[string]attr.Value) types.Object {
		typ := objectType.AttrTypes[name].(types.ObjectType)
		attributes := l3OutNullAttributes(typ)
		for attribute, value := range values {
			attributes[attribute] = value
		}
		return types.ObjectValueMust(typ.AttrTypes, attributes)
	}
	initial := l3OutBGPPeerModel{controls: map[string]types.Object{
		"bgp_controls": controlConfig("bgp_controls", map[string]attr.Value{
			"enabled": types.BoolValue(true), "send_extended_community": types.BoolValue(true),
			"send_domain_path": types.BoolValue(false),
		}),
		"private_as_controls": controlConfig("private_as_controls", map[string]attr.Value{
			"enabled": types.BoolValue(true), "remove_all": types.BoolValue(true),
		}),
	}}
	current, err := initial.ToPayload(key, initial, nil, types.StringNull())
	if err != nil {
		t.Fatal(err)
	}
	bgp := current["bgpControls"].(map[string]any)
	if bgp["sendExtendedCommunity"] != true || bgp["sendDomainPath"] != false {
		t.Fatal("extended community and domain path must be written independently")
	}
	private := current["privateASControls"].(map[string]any)
	if private["removeAll"] != true || private["removeExclusive"] != true || private["replaceWithLocalAS"] != false {
		t.Fatal("unexpected initial private-AS control flags")
	}

	update := l3OutBGPPeerModel{controls: map[string]types.Object{
		"bgp_controls": controlConfig("bgp_controls", nil),
		"private_as_controls": controlConfig("private_as_controls", map[string]attr.Value{
			"enabled": types.BoolValue(true), "remove_all": types.BoolValue(false),
		}),
	}}
	desired, err := update.ToPayload(key, update, current, types.StringNull())
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := desired["bgpControls"]; exists {
		t.Fatal("expected explicitly empty BGP controls to clear the object")
	}
	private = desired["privateASControls"].(map[string]any)
	if private["removeAll"] != false || private["removeExclusive"] != true || private["replaceWithLocalAS"] != false {
		t.Fatal("expected retained private-AS controls to preserve omitted settings and allow explicit false")
	}
	private["removeExclusive"] = false
	updated, err := initial.ToPayload(key, initial, desired, types.StringNull())
	if err != nil {
		t.Fatal(err)
	}
	private = updated["privateASControls"].(map[string]any)
	if private["removeAll"] != true || private["removeExclusive"] != true || private["replaceWithLocalAS"] != false {
		t.Fatal("enabling private-AS removal on a retained peer must also enable exclusive removal")
	}
}

func TestL3OutBGPPeerPatchPreservesAuthenticationAndReusesAddresses(t *testing.T) {
	const base = "/l3outTemplate/l3outs/0/interfaces/0/bgpPeers"
	retained := map[string]any{
		"peerAddressV4": "198.51.100.3", "authEnabled": true,
		"password":    map[string]any{"ref": "opaque-test-reference"},
		"description": "before", "peerPrefixRef": "existing-reference",
	}
	current := []any{
		map[string]any{"peerAddressV4": "198.51.100.2", "authEnabled": false},
		retained,
		map[string]any{"peerAddressV6": "2001:db8::8", "authEnabled": false},
	}
	config := l3OutBGPPeerModel{description: types.StringValue("after"), peerPrefixPolicyUUID: types.StringValue("")}
	keep, err := config.ToPayload(l3OutPeerKey{v4: "198.51.100.3"}, config, retained, types.StringNull())
	if err != nil {
		t.Fatal(err)
	}
	peerConfig := l3OutBGPPeerModel{remoteASN: types.Int64Value(65004)}
	replacement, err := peerConfig.ToPayload(
		l3OutPeerKey{v4: "198.51.100.2", v6: "2001:db8::8"}, peerConfig, nil, types.StringNull(),
	)
	if err != nil {
		t.Fatal(err)
	}
	operations := ndoapi.NewPatchOperations(nil, "")
	if err := l3OutAddBGPPeerPatchOperations(operations, base, current, []any{keep, replacement}); err != nil {
		t.Fatal(err)
	}
	want := []*ndoapi.PatchPayload{
		ndoapi.NewPatchPayload("replace", base+"/1/description", "after"),
		ndoapi.NewRemovePatchPayload(base + "/1/peerPrefixRef"),
		ndoapi.NewRemovePatchPayload(base + "/2"),
		ndoapi.NewRemovePatchPayload(base + "/0"),
		ndoapi.NewPatchPayload("add", base+"/-", map[string]any{
			"peerAddressV4": "198.51.100.2", "peerAddressV6": "2001:db8::8",
			"authEnabled": false, "peerAsn": int64(65004),
		}),
	}
	if got := operations.Operations(); !reflect.DeepEqual(got, want) {
		t.Fatal("unexpected peer operations or authentication material: verify indexes, order and scope")
	}
	if retained["description"] != "before" || retained["peerPrefixRef"] != "existing-reference" {
		t.Fatal("reconciliation mutated the API snapshot")
	}
}

func TestL3OutBGPPeerPasswordState(t *testing.T) {
	const key = "198.51.100.2"
	password := types.StringValue(t.Name())
	clear := types.StringValue("")
	for _, scenario := range []struct {
		name          string
		observedKey   string
		authenticated bool
		prior, want   types.String
	}{
		{"applied", key, true, password, password},
		{"drift disabled", key, false, password, types.StringNull()},
		{"drift enabled", key, true, clear, types.StringNull()},
		{"confirmed clear", key, false, clear, clear},
		{"changed key", key + ",2001:db8::8", true, password, types.StringNull()},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			observed := map[string]any{"authEnabled": scenario.authenticated, "peerAddressV4": key}
			if scenario.observedKey != key {
				observed["peerAddressV6"] = "2001:db8::8"
			}
			object := map[string]any{l3OutBGPPeersField: []any{observed}}
			state, err := l3OutBGPPeersFromNDO(object, testL3OutPeerPasswordMap(key, scenario.prior))
			if err != nil {
				t.Fatal(err)
			}
			peer := state.Elements()[scenario.observedKey].(types.Object)
			if !peer.Attributes()["password"].Equal(scenario.want) {
				t.Fatal("Unexpected password retention in resource state")
			}
			var diagnostics diag.Diagnostics
			source := l3OutBGPPeersDataSourceValue(state, &diagnostics)
			if diagnostics.HasError() {
				t.Fatal("Could not project the observed BGP peer into the data source")
			}
			attributes := source.Elements()[scenario.observedKey].(types.Object).Attributes()
			if _, present := attributes["password"]; present {
				t.Fatal("The data source must not contain a password field")
			}
			if !attributes["authentication_enabled"].Equal(types.BoolValue(scenario.authenticated)) {
				t.Fatal("The data source must retain observed authentication status")
			}
		})
	}
}

func TestL3OutBGPPeerPasswordWrites(t *testing.T) {
	const key = "198.51.100.2"
	const base = "/l3outTemplate/l3outs/0/interfaces/0/bgpPeers"
	password := types.StringValue(t.Name())
	rotated := types.StringValue(t.Name() + "Rotated")
	clear := types.StringValue("")
	omitted := types.StringNull()
	passwordPayload := map[string]any{"value": password.ValueString()}
	rotatedPayload := map[string]any{"value": rotated.ValueString()}
	for _, scenario := range []struct {
		name                  string
		exists, authenticated bool
		prior, config         types.String
		want                  []*ndoapi.PatchPayload
	}{
		{
			name: "created", config: password,
			want: []*ndoapi.PatchPayload{ndoapi.NewPatchPayload("add", base+"/-", map[string]any{
				"peerAddressV4": key, "authEnabled": true, "password": passwordPayload,
			})},
		},
		{name: "omitted", exists: true, authenticated: true, prior: password, config: omitted},
		{name: "unchanged", exists: true, authenticated: true, prior: password, config: password},
		{
			name: "rotated", exists: true, authenticated: true, prior: password, config: rotated,
			want: []*ndoapi.PatchPayload{ndoapi.NewPatchPayload("replace", base+"/0/password", rotatedPayload)},
		},
		{
			name: "restored", exists: true, prior: password, config: password,
			want: []*ndoapi.PatchPayload{
				ndoapi.NewPatchPayload("add", base+"/0/password", passwordPayload),
				ndoapi.NewPatchPayload("replace", base+"/0/authEnabled", true),
			},
		},
		{
			name: "cleared", exists: true, authenticated: true, prior: password, config: clear,
			want: []*ndoapi.PatchPayload{
				ndoapi.NewPatchPayload("replace", base+"/0/authEnabled", false),
				ndoapi.NewRemovePatchPayload(base + "/0/password"),
			},
		},
		{name: "already cleared", exists: true, prior: clear, config: clear},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			current := []any{}
			if scenario.exists {
				peer := map[string]any{"authEnabled": scenario.authenticated, "peerAddressV4": key}
				if scenario.authenticated {
					peer["password"] = map[string]any{"ref": "opaque-controller-reference"}
				}
				current = append(current, peer)
			}
			object := map[string]any{l3OutBGPPeersField: current}
			config := testL3OutPeerPasswordMap(key, scenario.config)
			if err := l3OutApplyBGPPeers(object, config, config, testL3OutPeerPasswordMap(key, scenario.prior)); err != nil {
				t.Fatal(err)
			}
			operations := ndoapi.NewPatchOperations(nil, "")
			if err := l3OutAddBGPPeerPatchOperations(operations, base, current, object[l3OutBGPPeersField].([]any)); err != nil {
				t.Fatal(err)
			}
			if got := operations.Operations(); len(got) != len(scenario.want) ||
				(len(got) > 0 && !reflect.DeepEqual(got, scenario.want)) {
				t.Fatal("Unexpected operations for the configured password transition")
			}
		})
	}
}

func testL3OutPeerPasswordMap(key string, password types.String) types.Map {
	objectType := l3OutBGPPeerObjectType()
	attributes := l3OutNullAttributes(objectType)
	attributes["password"] = password
	return types.MapValueMust(objectType, map[string]attr.Value{
		key: types.ObjectValueMust(objectType.AttrTypes, attributes),
	})
}

func TestL3OutInterfaceDataSourceOmitsBGPPeerPassword(t *testing.T) {
	const nodeKey = "1/101"
	const peerKey = "198.51.100.2"
	const interfaceKey = "interface"
	password := types.StringValue(t.Name())
	peers, err := l3OutBGPPeersFromNDO(
		map[string]any{l3OutBGPPeersField: []any{map[string]any{"authEnabled": true, "peerAddressV4": peerKey}}},
		testL3OutPeerPasswordMap(peerKey, password),
	)
	if err != nil {
		t.Fatal(err)
	}

	nodeType := l3OutNodeObjectType().(types.ObjectType)
	node := l3OutNullAttributes(nodeType)
	for _, collection := range l3OutNDOInterfaceCollections {
		ifaceType := nodeType.AttrTypes[collection.terraform].(types.MapType).ElemType.(types.ObjectType)
		iface := l3OutNullAttributes(ifaceType)
		iface["bgp_peers"] = peers
		node[collection.terraform] = types.MapValueMust(ifaceType, map[string]attr.Value{
			interfaceKey: types.ObjectValueMust(ifaceType.AttrTypes, iface),
		})
	}
	nodes := types.MapValueMust(nodeType, map[string]attr.Value{
		nodeKey: types.ObjectValueMust(nodeType.AttrTypes, node),
	})
	var diagnostics diag.Diagnostics
	observed := l3OutNodesDataSourceValue(nodes, &diagnostics)
	if diagnostics.HasError() {
		t.Fatal("Could not project the node with authenticated interfaces into the data source")
	}
	observedNode := observed.Elements()[nodeKey].(types.Object).Attributes()
	for _, collection := range l3OutNDOInterfaceCollections {
		iface := observedNode[collection.terraform].(types.Map).Elements()[interfaceKey].(types.Object).Attributes()
		peer := iface["bgp_peers"].(types.Map).Elements()[peerKey].(types.Object).Attributes()
		if _, present := peer["password"]; present || !peer["authentication_enabled"].Equal(types.BoolValue(true)) {
			t.Errorf("the data source must expose only the authentication status for %s peers", collection.terraform)
		}
	}
}
