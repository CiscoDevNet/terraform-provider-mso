package models

import (
	"slices"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/ciscoecosystem/mso-go-client/container"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestContractReferenceFromNDO(t *testing.T) {
	expected := ContractReference{SchemaID: "target-schema", TemplateName: "target-template", Name: "target-contract"}
	inputs := map[string]any{
		"structured": expected.ndoObject(),
		"path":       "/schemas/target-schema/templates/target-template/contracts/target-contract",
	}
	for name, input := range inputs {
		t.Run(name, func(t *testing.T) {
			reference, err := contractReferenceFromNDO(input)
			if err != nil {
				t.Fatal(err)
			}
			if reference != expected {
				t.Fatalf("unexpected contract reference %+v, want %+v", reference, expected)
			}
		})
	}
}

func TestESGContractCollectionPatchesUseCurrentIndexes(t *testing.T) {
	first := ContractReference{SchemaID: "schema", TemplateName: "template", Name: "first"}
	second := ContractReference{SchemaID: "schema", TemplateName: "template", Name: "second"}
	provider := ESGContractEntry{Reference: first, RelationshipType: "provider"}
	parent := contractTestESG(t, map[string]any{
		"contractRelationships": []any{
			map[string]any{"contractRef": first.ndoPath(), "relationshipType": "consumer"},
			map[string]any{"contractRef": first.ndoObject(), "relationshipType": "provider"},
			map[string]any{"contractRef": second.ndoPath(), "relationshipType": "provider"},
		},
	})
	index, found, err := FindESGContractEntry(parent.Object, ESGContractRelationship, provider)
	if err != nil || !found || index != 1 {
		t.Fatalf("expected provider at index 1, got %d, found %t, error %v", index, found, err)
	}
	operations := ndoapi.NewPatchOperations(parent.Object, parent.PatchPath())
	desired := []ESGContractEntry{provider, {Reference: second, RelationshipType: "consumer"}}
	if err := addESGContractPatches(operations, parent, ESGContractRelationship, desired); err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0)
	for _, operation := range operations.Operations() {
		got = append(got, operation.Operation+" "+operation.Path)
	}
	prefix := "/templates/0/anps/0/esgs/0/contractRelationships/"
	want := []string{"remove " + prefix + "2", "remove " + prefix + "0", "add " + prefix + "-"}
	if !slices.Equal(got, want) {
		t.Fatalf("unexpected contract operations %v, want %v", got, want)
	}
}

func TestESGContractCollectionResolvesComputedConfiguration(t *testing.T) {
	kind := ESGContractRelationship
	objectType := types.ObjectType{AttrTypes: esgContractAttributeTypes(kind)}
	configured := types.SetValueMust(objectType, []attr.Value{
		types.ObjectValueMust(objectType.AttrTypes, map[string]attr.Value{
			"name":          types.StringUnknown(),
			"schema_id":     types.StringNull(),
			"template_name": types.StringNull(),
			"type":          types.StringValue("consumer"),
		}),
	})
	want := ESGContractEntry{
		Reference:        ContractReference{SchemaID: "schema", TemplateName: "template", Name: "contract"},
		RelationshipType: "consumer",
	}
	planned, diagnostics := esgContractEntrySet([]ESGContractEntry{want}, kind)
	if diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	entries, err := esgContractEntriesFromTerraform(configured, planned, "schema", "template", kind)
	if err != nil || !slices.Equal(entries, []ESGContractEntry{want}) {
		t.Fatalf("unexpected contract entries %v, error %v", entries, err)
	}
}

func contractTestESG(t *testing.T, object map[string]any) ndoapi.ResolvedObject {
	t.Helper()
	object["name"] = "esg"
	response, err := container.Consume(map[string]any{"templates": []any{map[string]any{
		"name": "template",
		"anps": []any{map[string]any{"name": "anp", "esgs": []any{object}}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	document, err := ndoapi.SchemaFromResponse("schema", response)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := document.FindRequired(ESGPath("template", "anp", "esg"))
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}
