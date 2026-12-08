package models

import (
	"reflect"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestESGEPGSelectorReferenceReadForms(t *testing.T) {
	tests := []struct {
		kind   ESGEPGSelectorKind
		path   string
		object map[string]any
	}{
		{
			kind:   ESGEPGSelector,
			path:   "/schemas/schema/templates/template/anps/anp/epgs/epg",
			object: map[string]any{"schemaId": "schema", "templateName": "template", "anpName": "anp", "epgName": "epg"},
		},
		{
			kind:   ESGExternalEPGSelector,
			path:   "/schemas/schema/templates/template/externalEpgs/epg",
			object: map[string]any{"schemaId": "schema", "templateName": "template", "externalEpgName": "epg"},
		},
	}
	for _, test := range tests {
		t.Run(string(test.kind), func(t *testing.T) {
			field := test.kind.referenceField()
			pathEntry, err := test.kind.EntryFromNDO(map[string]any{field: test.path})
			if err != nil {
				t.Fatal(err)
			}
			objectEntry, err := test.kind.EntryFromNDO(map[string]any{field: test.object})
			if err != nil {
				t.Fatal(err)
			}
			if !pathEntry.Reference.Equal(objectEntry.Reference) {
				t.Fatalf("reference read forms differ: %s vs %s", pathEntry.Reference, objectEntry.Reference)
			}
			if payload := test.kind.Payload(pathEntry)[field]; !reflect.DeepEqual(payload, test.object) {
				t.Fatalf("unexpected payload: %#v", payload)
			}
			if _, err := test.kind.EntryFromNDO(map[string]any{field: "/schemas/schema"}); err == nil {
				t.Fatal("expected invalid path error")
			}
		})
	}
}

func TestESGEPGSelectorDefaultScopeAndImportID(t *testing.T) {
	parent := ESGEPGSelectorParent{
		SchemaID: types.StringValue("own/ing%"), TemplateName: types.StringValue("owning-template"),
		ANPName: types.StringValue("owning-anp"), ESGName: types.StringValue("owning-esg"),
	}
	for _, kind := range []ESGEPGSelectorKind{ESGEPGSelector, ESGExternalEPGSelector} {
		t.Run(string(kind), func(t *testing.T) {
			attributes := map[string]attr.Value{"name": types.StringValue("target/%"),
				"schema_id": types.StringNull(), "template_name": types.StringValue("other")}
			if kind == ESGEPGSelector {
				attributes["anp_name"] = types.StringNull()
			}
			reference := types.ObjectValueMust(kind.referenceAttributeTypes(), attributes)
			effective, diagnostics := kind.EffectiveReference(reference, parent)
			if diagnostics.HasError() || !kind.HasCompleteReference(effective) {
				t.Fatalf("failed to fill scope: %v, %s", diagnostics, effective)
			}
			got := effective.Attributes()
			if got["schema_id"] != parent.SchemaID || got["template_name"] != types.StringValue("other") {
				t.Fatalf("incorrect effective scope: %s", effective)
			}
			if kind == ESGEPGSelector && got["anp_name"] != parent.ANPName {
				t.Fatalf("incorrect effective ANP: %s", effective)
			}
			id := kind.ImportID(parent, effective)
			decodedParent, decodedReference, err := kind.ParseImportID(id)
			if err != nil || parent != decodedParent || !effective.Equal(decodedReference) {
				t.Fatalf("invalid round trip for %q: %v", id, err)
			}
			if _, _, err := kind.ParseImportID(id + "%"); err == nil {
				t.Fatal("expected malformed ID error")
			}
		})
	}
}

func TestESGEPGSelectorInlineOperationsPreserveIndexes(t *testing.T) {
	kind := ESGEPGSelector
	old := []any{
		map[string]any{"epgRef": "/schemas/schema/templates/template/anps/anp/epgs/remove-a"},
		map[string]any{"epgRef": "/schemas/schema/templates/template/anps/anp/epgs/keep", "description": "original"},
		map[string]any{"epgRef": "/schemas/schema/templates/template/anps/anp/epgs/remove-b"},
	}
	document := map[string]any{
		"templates": []any{map[string]any{"name": "template", "anps": []any{map[string]any{
			"name": "anp", "esgs": []any{map[string]any{"name": "esg", kind.Collection(): old}},
		}}}},
	}
	parent, found, err := ESGPath("template", "anp", "esg").ResolveObjectFromResponse(document)
	if !found || err != nil {
		t.Fatalf("failed to resolve parent: %v", err)
	}
	builder := ndoapi.NewPatchOperations(parent.Object, parent.PatchPath())
	entries := []ESGEPGSelectorEntry{
		{Reference: kind.referenceValue([]string{"schema", "template", "anp", "keep"}), Description: types.StringValue("changed")},
		{Reference: kind.referenceValue([]string{"schema", "template", "anp", "add"})},
	}
	if err := kind.addInlineOperations(builder, parent, entries); err != nil {
		t.Fatal(err)
	}
	prefix := parent.PatchPath() + "/" + kind.Collection()
	var observed []string
	for _, operation := range builder.Operations() {
		observed = append(observed, operation.Operation+" "+operation.Path)
	}
	expected := []string{"replace " + prefix + "/1/description", "remove " + prefix + "/2", "remove " + prefix + "/0", "add " + prefix + "/-"}
	if !reflect.DeepEqual(observed, expected) {
		t.Fatalf("unexpected operation order: %v, want %v", observed, expected)
	}
}
