package models

import (
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestESGTagSelectorImportIDRoundTrip(t *testing.T) {
	identity := ESGTagSelectorIdentityModel{
		SchemaID:     types.StringValue("schema"),
		TemplateName: types.StringValue("template"),
		ANPName:      types.StringValue("anp"),
		ESGName:      types.StringValue("esg"),
		Key:          types.StringValue("example/key%v"),
		Operator:     types.StringValue("regex"),
		Value:        types.StringValue("region/.+"),
	}
	parsed, err := ParseESGTagSelectorID(identity.ID())
	if err != nil {
		t.Fatal(err)
	}
	if parsed != identity {
		t.Fatalf("parsed identity %#v, want %#v", parsed, identity)
	}
}

func TestESGTagSelectorInlineOperationsPreserveIndexes(t *testing.T) {
	selector := func(value, description string) map[string]any {
		return map[string]any{
			"key": "environment", "operator": "equals", "value": value, "description": description,
		}
	}
	parentPath := ESGPath("template", "anp", "esg")
	response := map[string]any{
		"templates": []any{map[string]any{
			"name": "template",
			"anps": []any{map[string]any{
				"name": "anp",
				"esgs": []any{map[string]any{
					"name": "esg",
					"tagSelectors": []any{
						selector("remove-first", ""),
						selector("retain", "Old description"),
						selector("remove-last", ""),
					},
				}},
			}},
		}},
	}
	parent, found, err := parentPath.ResolveObjectFromResponse(response)
	if err != nil || !found {
		t.Fatalf("could not resolve parent: found=%t err=%v", found, err)
	}
	operations := ndoapi.NewPatchOperations(parent.Object, parent.PatchPath())
	desired := []ESGTagSelectorEntry{
		{
			Key: types.StringValue("environment"), Operator: types.StringValue("equals"),
			Value: types.StringValue("retain"), Description: types.StringValue("New description"),
		},
		{
			Key: types.StringValue("environment"), Operator: types.StringValue("equals"),
			Value: types.StringValue("append"), Description: types.StringNull(),
		},
	}
	if err := addESGTagSelectorOperations(operations, parent, desired); err != nil {
		t.Fatal(err)
	}
	patches := operations.Operations()
	collectionPath := parent.PatchPath() + "/tagSelectors"
	wantPaths := []string{"/1/description", "/2", "/0", "/-"}
	wantOps := []string{"replace", "remove", "remove", "add"}
	if len(patches) != len(wantOps) {
		t.Fatalf("got %d patches, want %d", len(patches), len(wantOps))
	}
	for index, patch := range patches {
		if patch.Operation != wantOps[index] || patch.Path != collectionPath+wantPaths[index] {
			t.Fatalf("patch %d: got %s %s, want %s %s", index, patch.Operation, patch.Path, wantOps[index], wantPaths[index])
		}
	}
}
