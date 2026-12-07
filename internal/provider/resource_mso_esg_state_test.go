package provider

import (
	"reflect"
	"strings"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestESGPatchIgnoresUnmanagedVRF(t *testing.T) {
	plan := models.ESGModel{
		SchemaID:     types.StringValue("schema-123"),
		TemplateName: types.StringValue("template"),
		Description:  types.StringValue("updated"),
		VRF:          testESGVRFValue("prior-vrf", types.StringNull(), types.StringNull()),
	}
	configuration := models.ESGModel{Description: plan.Description}
	resolved := ndoapi.ResolvedObject{Object: map[string]any{
		"description": "initial",
		"vrfRef":      "/schemas/schema-123/templates/template/vrfs/new-vrf",
	}}

	var diagnostics diag.Diagnostics
	operations := models.BuildESGPatchOperations(t.Context(), resolved, plan, configuration, &diagnostics).Operations()
	if diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diagnostics)
	}
	if len(operations) != 1 || operations[0].Path != "/description" || operations[0].Value != "updated" {
		t.Fatalf("expected a description-only patch, got %#v", operations)
	}
}

func TestESGPatchSkipsUnchangedVRF(t *testing.T) {
	plan := models.ESGModel{
		SchemaID:     types.StringValue("schema-123"),
		TemplateName: types.StringValue("template"),
		VRF:          testESGVRFValue("vrf", types.StringNull(), types.StringNull()),
	}
	configuration := models.ESGModel{VRF: plan.VRF}
	resolved := ndoapi.ResolvedObject{Object: map[string]any{
		"vrfRef": "/schemas/schema-123/templates/template/vrfs/vrf",
	}}

	var diagnostics diag.Diagnostics
	operations := models.BuildESGPatchOperations(t.Context(), resolved, plan, configuration, &diagnostics).Operations()
	if diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diagnostics)
	}
	if len(operations) != 0 {
		t.Fatalf("expected no PATCH operations for an unchanged VRF, got %#v", operations)
	}
}

func TestESGPatchPreservesOmittedVRFScope(t *testing.T) {
	omitted := types.StringNull()
	unknown := types.StringUnknown()
	const name = "new-vrf"
	resolved := ndoapi.ResolvedObject{Object: map[string]any{
		"vrfRef": "/schemas/remote-schema/templates/remote-template/vrfs/old-vrf",
	}}
	for _, test := range []struct {
		name                  string
		planned, configured   types.Object
		wantSchema, wantScope string
	}{
		{
			name:       "omitted scope with unknown plan values",
			planned:    testESGVRFValue(name, unknown, unknown),
			configured: testESGVRFValue(name, omitted, omitted),
			wantSchema: "remote-schema",
			wantScope:  "remote-template",
		},
		{
			name:       "omitted schema with prior plan value",
			planned:    testESGVRFValue(name, types.StringValue("prior-schema"), types.StringValue("new-template")),
			configured: testESGVRFValue(name, omitted, types.StringValue("new-template")),
			wantSchema: "remote-schema",
			wantScope:  "new-template",
		},
		{
			name:       "omitted template with prior plan value",
			planned:    testESGVRFValue(name, types.StringValue("new-schema"), types.StringValue("prior-template")),
			configured: testESGVRFValue(name, types.StringValue("new-schema"), omitted),
			wantSchema: "new-schema",
			wantScope:  "remote-template",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan := models.ESGModel{
				SchemaID:     types.StringValue("local-schema"),
				TemplateName: types.StringValue("local-template"),
				VRF:          test.planned,
			}
			configuration := models.ESGModel{VRF: test.configured}
			var diagnostics diag.Diagnostics
			operations := models.BuildESGPatchOperations(t.Context(), resolved, plan, configuration, &diagnostics)
			if diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diagnostics)
			}
			patches := operations.Operations()
			if len(patches) != 1 || patches[0].Path != "/vrfRef" {
				t.Fatalf("expected one VRF patch, got %#v", patches)
			}
			want := map[string]any{
				"vrfName":      name,
				"schemaId":     test.wantSchema,
				"templateName": test.wantScope,
			}
			if got := patches[0].Value; !reflect.DeepEqual(got, want) {
				t.Fatalf("unexpected VRF patch value: got %#v, want %#v", got, want)
			}
		})
	}
}

func TestESGStateKeepsConfirmedIdentityOnDecodeError(t *testing.T) {
	ctx := t.Context()
	state := tfsdk.State{Schema: models.ESGResourceSchema()}
	state.RemoveResource(ctx)
	if diagnostics := state.SetAttribute(ctx, path.Root("description"), "prior description"); diagnostics.HasError() {
		t.Fatalf("could not initialize state: %v", diagnostics)
	}
	identitySchema := models.ESGIdentitySchema()
	identity := tfsdk.ResourceIdentity{
		Schema: identitySchema,
		Raw:    tftypes.NewValue(identitySchema.Type().TerraformType(ctx), nil),
	}
	selector := models.ESGModel{
		SchemaID:     types.StringValue("schema-123"),
		TemplateName: types.StringValue("template"),
		ANPName:      types.StringValue("anp"),
		Name:         types.StringValue("esg"),
	}
	object := map[string]any{"name": "esg", "description": 42}

	var diagnostics diag.Diagnostics
	err := setESGResourceStateFromNDOObject(ctx, selector, object, &state, &identity, &diagnostics)
	if err == nil || !strings.Contains(err.Error(), "description") {
		t.Fatalf("expected a description decode error, got %v", err)
	}
	var identifier, description types.String
	var writtenIdentity models.ESGIdentityModel
	diagnostics.Append(state.GetAttribute(ctx, path.Root("id"), &identifier)...)
	diagnostics.Append(state.GetAttribute(ctx, path.Root("description"), &description)...)
	diagnostics.Append(identity.Get(ctx, &writtenIdentity)...)
	if diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diagnostics)
	}
	const wantID = "schema-123/template/anp/esg"
	if got := identifier.ValueString(); got != wantID || writtenIdentity.ID() != wantID {
		t.Fatalf("expected ID %q in state and identity, got state %q and identity %q", wantID, got, writtenIdentity.ID())
	}
	if got := description.ValueString(); got != "prior description" {
		t.Fatalf("expected description to stay unchanged after decode error, got %q", got)
	}
}

func testESGVRFValue(name string, schemaID, templateName types.String) types.Object {
	return types.ObjectValueMust(map[string]attr.Type{
		"name":          types.StringType,
		"schema_id":     types.StringType,
		"template_name": types.StringType,
	}, map[string]attr.Value{
		"name":          types.StringValue(name),
		"schema_id":     schemaID,
		"template_name": templateName,
	})
}
