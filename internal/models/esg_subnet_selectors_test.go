package models

import (
	"reflect"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestESGSubnetIPValidator(t *testing.T) {
	cases := []struct {
		value string
		valid bool
	}{
		{value: "192.0.2.15", valid: true},
		{value: "192.0.2.15/24", valid: true},
		{value: "2001:DB8::7", valid: true},
		{value: "2001:DB8::7/56", valid: true},
		{value: "198.51.100.1/33"},
		{value: "2001:db8::1/129"},
		{value: "fe80::1%eth0"},
		{value: "invalid"},
	}
	for _, testCase := range cases {
		t.Run(testCase.value, func(t *testing.T) {
			request := validator.StringRequest{ConfigValue: types.StringValue(testCase.value), Path: path.Root("ip")}
			var response validator.StringResponse
			esgSubnetIPValidator{}.ValidateString(t.Context(), request, &response)
			if got := !response.Diagnostics.HasError(); got != testCase.valid {
				t.Fatalf("valid IP or CIDR = %t, want %t", got, testCase.valid)
			}
		})
	}
}

func TestESGSubnetSelectorExternalDefaultsInState(t *testing.T) {
	entry, err := esgSubnetSelectorEntryFromNDO(ESGSubnetSelectorExternal, map[string]any{"ip": "2001:DB8::7/56"})
	if err != nil {
		t.Fatal(err)
	}
	if entry.IP != "2001:DB8::7/56" || !entry.Description.Equal(types.StringValue("")) ||
		!entry.Shared.Equal(types.BoolValue(false)) {
		t.Fatalf("unexpected decoded entry: %+v", entry)
	}
}

func TestESGSubnetSelectorsPreserveOmittedMutableFields(t *testing.T) {
	fieldTypes := map[string]attr.Type{"description": types.StringType, "shared": types.BoolType}
	elementType := types.ObjectType{AttrTypes: fieldTypes}
	plan := types.MapValueMust(elementType, map[string]attr.Value{
		"192.0.2.0/24": types.ObjectValueMust(fieldTypes, map[string]attr.Value{
			"description": types.StringValue("prior"),
			"shared":      types.BoolValue(true),
		}),
	})
	config := types.MapValueMust(elementType, map[string]attr.Value{
		"192.0.2.0/24": types.ObjectValueMust(fieldTypes, map[string]attr.Value{
			"description": types.StringNull(),
			"shared":      types.BoolNull(),
		}),
	})
	var diagnostics diag.Diagnostics
	entries := esgSubnetSelectorsFromTerraform(plan, config, "external_subnet_selectors", &diagnostics)
	if diagnostics.HasError() || len(entries) != 1 {
		t.Fatalf("expected one configured selector: entries=%v diagnostics=%v", entries, diagnostics)
	}
	entry := entries["192.0.2.0/24"]
	if !entry.Description.IsNull() || !entry.Shared.IsNull() {
		t.Fatalf("omitted fields must remain unmanaged, got %+v", entry)
	}
}

func TestESGSubnetSelectorsPatchOrdering(t *testing.T) {
	esg := map[string]any{
		"name": "test",
		"extSubnetSelectors": []any{
			map[string]any{"ip": "192.0.2.1", "description": "retained", "shared": true},
			map[string]any{"ip": "192.0.2.2"},
			map[string]any{"ip": "192.0.2.3", "description": "cleared"},
			map[string]any{"ip": "192.0.2.4"},
		},
	}
	path := ndoapi.NewPath(ndoapi.PathStep{
		Field: "esgs",
		Selector: &ndoapi.ObjectSelector{
			Keys: []ndoapi.ObjectIdentifier{{Field: "name", Value: "test"}},
		},
	})
	resolved, found, err := path.ResolveObjectFromResponse(map[string]any{"esgs": []any{esg}})
	if err != nil || !found {
		t.Fatalf("could not resolve ESG: found=%t err=%v", found, err)
	}
	desired := map[string]ESGSubnetSelectorEntry{
		"192.0.2.1": {IP: "192.0.2.1"},
		"192.0.2.3": {IP: "192.0.2.3", Description: types.StringValue("")},
		"192.0.2.5": {IP: "192.0.2.5", Shared: types.BoolValue(false)},
	}
	operations := ndoapi.NewPatchOperations(resolved.Object, resolved.PatchPath())
	if err := patchESGSubnetSelectors(ESGSubnetSelectorExternal, desired, resolved, operations); err != nil {
		t.Fatal(err)
	}

	got := operations.Operations()
	want := []*ndoapi.PatchPayload{
		ndoapi.NewRemovePatchPayload("/esgs/0/extSubnetSelectors/2/description"),
		ndoapi.NewRemovePatchPayload("/esgs/0/extSubnetSelectors/3"),
		ndoapi.NewRemovePatchPayload("/esgs/0/extSubnetSelectors/1"),
		ndoapi.NewPatchPayload("add", "/esgs/0/extSubnetSelectors/-", map[string]any{"ip": "192.0.2.5", "shared": false}),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected patches: got %v, want %v", got, want)
	}
}
