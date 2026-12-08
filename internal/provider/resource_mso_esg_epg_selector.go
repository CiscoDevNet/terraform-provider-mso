package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/ciscoecosystem/mso-go-client/container"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)

var (
	_ resource.ResourceWithConfigure   = &esgEPGSelectorResource{}
	_ resource.ResourceWithIdentity    = &esgEPGSelectorResource{}
	_ resource.ResourceWithImportState = &esgEPGSelectorResource{}
	_ resource.ResourceWithModifyPlan  = &esgEPGSelectorResource{}
)

type esgEPGSelectorResource struct {
	kind   models.ESGEPGSelectorKind
	client *client.Client
}

func NewESGEPGSelectorResource() resource.Resource {
	return &esgEPGSelectorResource{kind: models.ESGEPGSelector}
}

func NewESGExternalEPGSelectorResource() resource.Resource {
	return &esgEPGSelectorResource{kind: models.ESGExternalEPGSelector}
}

func init() {
	registerResource("mso_esg_epg_selector", NewESGEPGSelectorResource)
	registerResource("mso_esg_external_epg_selector", NewESGExternalEPGSelectorResource)
}

func (r *esgEPGSelectorResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + r.kind.TerraformSuffix()
}

func (r *esgEPGSelectorResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = r.kind.ResourceSchema()
}

func (r *esgEPGSelectorResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = r.kind.ResourceIdentitySchema()
}

func (r *esgEPGSelectorResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	configuredClient, ok := request.ProviderData.(*client.Client)
	if !ok {
		response.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Client, got %T", request.ProviderData),
		)
		return
	}
	r.client = configuredClient
}

type esgEPGSelectorStateReader interface {
	Get(context.Context, any) diag.Diagnostics
}

func readESGEPGSelector(ctx context.Context, kind models.ESGEPGSelectorKind, reader esgEPGSelectorStateReader, diagnostics *diag.Diagnostics) (models.ESGEPGSelectorParent, models.ESGEPGSelectorEntry) {
	if kind == models.ESGExternalEPGSelector {
		var data models.ESGExternalEPGSelectorModel
		diagnostics.Append(reader.Get(ctx, &data)...)
		return data.ESGEPGSelectorParent, models.ESGEPGSelectorEntry{Reference: data.ExternalEPG, Description: data.Description}
	}
	var data models.ESGEPGSelectorModel
	diagnostics.Append(reader.Get(ctx, &data)...)
	return data.ESGEPGSelectorParent, models.ESGEPGSelectorEntry{Reference: data.EPG, Description: data.Description}
}

// ModifyPlan compares effective target identities after resolving scope defaults.
// Omitting an explicit locator therefore behaves like supplying the parent locator.
func (r *esgEPGSelectorResource) ModifyPlan(ctx context.Context, request resource.ModifyPlanRequest, response *resource.ModifyPlanResponse) {
	if request.Plan.Raw.IsNull() {
		return
	}
	parent, _ := readESGEPGSelector(ctx, r.kind, request.Plan, &response.Diagnostics)
	_, configured := readESGEPGSelector(ctx, r.kind, request.Config, &response.Diagnostics)
	if response.Diagnostics.HasError() || configured.Reference.IsNull() {
		return
	}
	reference, diagnostics := r.kind.EffectiveReference(configured.Reference, parent)
	response.Diagnostics.Append(diagnostics...)
	attributePath := path.Root(r.kind.ReferenceAttribute())
	response.Diagnostics.Append(response.Plan.SetAttribute(ctx, attributePath, reference)...)
	if response.Diagnostics.HasError() || request.State.Raw.IsNull() {
		return
	}
	_, prior := readESGEPGSelector(ctx, r.kind, request.State, &response.Diagnostics)
	if !response.Diagnostics.HasError() && !prior.Reference.Equal(reference) {
		response.RequiresReplace = append(response.RequiresReplace, attributePath)
	}
}

func (r *esgEPGSelectorResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	parent, plan := readESGEPGSelector(ctx, r.kind, request.Plan, &response.Diagnostics)
	_, configuration := readESGEPGSelector(ctx, r.kind, request.Config, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	reference, diagnostics := r.kind.EffectiveReference(configuration.Reference, parent)
	response.Diagnostics.Append(diagnostics...)
	if response.Diagnostics.HasError() {
		return
	}
	if !r.kind.HasCompleteReference(reference) {
		response.Diagnostics.AddAttributeError(
			path.Root(r.kind.ReferenceAttribute()),
			"Incomplete "+r.kind.Title()+" Reference",
			"The complete EPG reference is required.",
		)
		return
	}
	plan.Reference = reference
	schemaID := parent.SchemaID.ValueString()
	schema, err := ndoapi.GetSchema(r.client, schemaID)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	esg, err := schema.FindRequired(parent.Path())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	found, _, err := r.kind.Locate(esg, reference)
	if err != nil {
		response.Diagnostics.AddError("Failed to Read "+r.kind.Title(), err.Error())
		return
	}
	if found != nil {
		response.Diagnostics.AddError(r.kind.Title()+" Already Exists", "Import the existing selector to manage it.")
		return
	}
	collection := r.kind.Collection()
	_, exists, err := ndoapi.ListField(esg.Object, collection, ndoapi.OptionalField)
	if err != nil {
		response.Diagnostics.AddError("Failed to Read "+r.kind.Title()+" Collection", err.Error())
		return
	}
	collectionPath := esg.PatchPath() + "/" + collection
	payload := r.kind.Payload(plan)
	operation := ndoapi.NewPatchPayload("add", collectionPath+"/-", payload)
	if !exists {
		operation = ndoapi.NewPatchPayload("add", collectionPath, []map[string]any{payload})
	}
	patched, err := r.client.PatchbyID(ndoapi.SchemaEndpoint(schemaID), operation)
	if err != nil {
		response.Diagnostics.AddError("Failed to Create "+r.kind.Title(), err.Error())
		return
	}
	r.refresh(ctx, parent, plan, patched, true, &response.State, response.Identity, &response.Diagnostics)
}

func (r *esgEPGSelectorResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	parent, state := readESGEPGSelector(ctx, r.kind, request.State, &response.Diagnostics)
	if !response.Diagnostics.HasError() {
		r.refresh(ctx, parent, state, nil, false, &response.State, response.Identity, &response.Diagnostics)
	}
}

func (r *esgEPGSelectorResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	parent, prior := readESGEPGSelector(ctx, r.kind, request.State, &response.Diagnostics)
	_, plan := readESGEPGSelector(ctx, r.kind, request.Plan, &response.Diagnostics)
	_, configuration := readESGEPGSelector(ctx, r.kind, request.Config, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	schemaID := parent.SchemaID.ValueString()
	schema, err := ndoapi.GetSchema(r.client, schemaID)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	object, objectPath, err := findESGEPGSelector(schema, r.kind, parent, prior)
	if err != nil {
		response.Diagnostics.AddError(esgEPGSelectorDiagnosticTitle(r.kind, err), err.Error())
		return
	}
	operations := ndoapi.NewPatchOperations(object, objectPath)
	if !configuration.Description.IsNull() {
		operations.SetString("description", tfplugin.KnownStringPointer(plan.Description), nil, true)
	}
	if len(operations.Operations()) == 0 {
		r.setFromObject(ctx, parent, prior, object, &response.State, response.Identity, &response.Diagnostics)
		return
	}
	patched, err := operations.Apply(r.client, ndoapi.SchemaEndpoint(schemaID))
	if err != nil {
		response.Diagnostics.AddError("Failed to Update "+r.kind.Title(), err.Error())
		return
	}
	r.refresh(ctx, parent, prior, patched, true, &response.State, response.Identity, &response.Diagnostics)
}

func (r *esgEPGSelectorResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	parent, prior := readESGEPGSelector(ctx, r.kind, request.State, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	schemaID := parent.SchemaID.ValueString()
	schema, err := ndoapi.GetSchema(r.client, schemaID)
	var objectPath string
	if err == nil {
		_, objectPath, err = findESGEPGSelector(schema, r.kind, parent, prior)
	}
	if isESGEPGSelectorMissing(err) {
		response.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		response.Diagnostics.AddError(esgEPGSelectorDiagnosticTitle(r.kind, err), err.Error())
		return
	}
	if _, err := r.client.PatchbyID(ndoapi.SchemaEndpoint(schemaID), ndoapi.NewRemovePatchPayload(objectPath)); err != nil {
		response.Diagnostics.AddError("Failed to Delete "+r.kind.Title(), err.Error())
		return
	}
	response.State.RemoveResource(ctx)
}

func (r *esgEPGSelectorResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	var parent models.ESGEPGSelectorParent
	var entry models.ESGEPGSelectorEntry
	if request.ID != "" {
		var err error
		parent, entry.Reference, err = r.kind.ParseImportID(request.ID)
		if err != nil {
			response.Diagnostics.AddError("Invalid "+r.kind.Title()+" Import ID", err.Error())
			return
		}
	} else if r.kind == models.ESGExternalEPGSelector {
		var identity models.ESGExternalEPGSelectorIdentityModel
		response.Diagnostics.Append(request.Identity.Get(ctx, &identity)...)
		parent, entry.Reference = identity.ESGEPGSelectorParent, identity.Reference()
	} else {
		var identity models.ESGEPGSelectorIdentityModel
		response.Diagnostics.Append(request.Identity.Get(ctx, &identity)...)
		parent, entry.Reference = identity.ESGEPGSelectorParent, identity.Reference()
	}
	if response.Diagnostics.HasError() {
		return
	}
	r.setIdentityState(ctx, parent, entry, &response.State, response.Identity, &response.Diagnostics)
}

var errESGEPGSelectorNotFound = errors.New("ESG EPG selector not found")

func findESGEPGSelector(schema *ndoapi.Schema, kind models.ESGEPGSelectorKind, parent models.ESGEPGSelectorParent, entry models.ESGEPGSelectorEntry) (map[string]any, string, error) {
	esg, err := schema.FindRequired(parent.Path())
	if err != nil {
		return nil, "", err
	}
	object, objectPath, err := kind.Locate(esg, entry.Reference)
	if err == nil && object == nil {
		err = errESGEPGSelectorNotFound
	}
	return object, objectPath, err
}

func esgEPGSelectorDiagnosticTitle(kind models.ESGEPGSelectorKind, err error) string {
	if errors.Is(err, errESGEPGSelectorNotFound) {
		return kind.Title() + " Not Found"
	}
	return esgDiagnosticTitle(err, "")
}

func isESGEPGSelectorMissing(err error) bool {
	var missingPath *ndoapi.SchemaPathNotFoundError
	return errors.Is(err, ndoapi.ErrNotFound) || errors.Is(err, errESGEPGSelectorNotFound) || errors.As(err, &missingPath)
}

func (r *esgEPGSelectorResource) refresh(ctx context.Context, parent models.ESGEPGSelectorParent, entry models.ESGEPGSelectorEntry, patched *container.Container, afterPatch bool, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	schemaID := parent.SchemaID.ValueString()
	var patchErr error
	if afterPatch {
		var schema *ndoapi.Schema
		schema, patchErr = ndoapi.SchemaFromResponse(schemaID, patched)
		if patchErr == nil {
			patchErr = r.readFromSchema(ctx, schema, parent, entry, state, identity, diagnostics)
		}
		if patchErr == nil || diagnostics.HasError() {
			return
		}
	}

	schema, err := ndoapi.GetSchema(r.client, schemaID)
	if err == nil {
		err = r.readFromSchema(ctx, schema, parent, entry, state, identity, diagnostics)
	}
	if err == nil || diagnostics.HasError() {
		return
	}
	if afterPatch {
		r.setIdentityState(ctx, parent, entry, state, identity, diagnostics)
		diagnostics.AddError("Failed to Refresh "+r.kind.Title()+" After Apply",
			fmt.Sprintf("PATCH response: %s. GET fallback: %s.", patchErr, err))
		return
	}
	if isESGEPGSelectorMissing(err) {
		state.RemoveResource(ctx)
		return
	}
	diagnostics.AddError(esgEPGSelectorDiagnosticTitle(r.kind, err), err.Error())
}

func (r *esgEPGSelectorResource) readFromSchema(ctx context.Context, schema *ndoapi.Schema, parent models.ESGEPGSelectorParent, prior models.ESGEPGSelectorEntry, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) error {
	found, _, err := findESGEPGSelector(schema, r.kind, parent, prior)
	if err != nil {
		return err
	}
	entry, err := r.kind.EntryFromNDO(found)
	if err != nil {
		return err
	}
	r.setDecodedState(ctx, parent, entry, state, identity, diagnostics)
	return nil
}

func (r *esgEPGSelectorResource) setIdentityState(ctx context.Context, parent models.ESGEPGSelectorParent, entry models.ESGEPGSelectorEntry, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	diagnostics.Append(state.SetAttribute(ctx, path.Root("id"), r.kind.ImportID(parent, entry.Reference))...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("schema_id"), parent.SchemaID)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("template_name"), parent.TemplateName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("anp_name"), parent.ANPName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("esg_name"), parent.ESGName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root(r.kind.ReferenceAttribute()), entry.Reference)...)
	if identity != nil && !diagnostics.HasError() {
		diagnostics.Append(identity.Set(ctx, r.kind.Identity(parent, entry.Reference))...)
	}
}

func (r *esgEPGSelectorResource) setDecodedState(ctx context.Context, parent models.ESGEPGSelectorParent, entry models.ESGEPGSelectorEntry, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	diagnostics.Append(state.Set(ctx, r.kind.TerraformState(parent, entry))...)
	if identity != nil && !diagnostics.HasError() {
		diagnostics.Append(identity.Set(ctx, r.kind.Identity(parent, entry.Reference))...)
	}
}

func (r *esgEPGSelectorResource) setFromObject(ctx context.Context, parent models.ESGEPGSelectorParent, prior models.ESGEPGSelectorEntry, object map[string]any, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	entry, err := r.kind.EntryFromNDO(object)
	if err != nil {
		r.setIdentityState(ctx, parent, prior, state, identity, diagnostics)
		diagnostics.AddError("Failed to Read "+r.kind.Title()+" After Apply", err.Error())
		return
	}
	r.setDecodedState(ctx, parent, entry, state, identity, diagnostics)
}
