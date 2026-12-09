package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/ciscoecosystem/mso-go-client/container"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.ResourceWithConfigure = &ESGTagSelectorResource{}
var _ resource.ResourceWithIdentity = &ESGTagSelectorResource{}
var _ resource.ResourceWithImportState = &ESGTagSelectorResource{}

type ESGTagSelectorResource struct {
	client *client.Client
}

func NewESGTagSelectorResource() resource.Resource {
	return &ESGTagSelectorResource{}
}

func init() {
	registerResource("mso_esg_tag_selector", NewESGTagSelectorResource)
}

func (r *ESGTagSelectorResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = fmt.Sprintf("%s_esg_tag_selector", request.ProviderTypeName)
}

func (r *ESGTagSelectorResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = models.ESGTagSelectorResourceSchema()
}

func (r *ESGTagSelectorResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = models.ESGTagSelectorIdentitySchema()
}

func (r *ESGTagSelectorResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	configuredClient, ok := request.ProviderData.(*client.Client)
	if !ok {
		response.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *client.Client, got %T", request.ProviderData))
		return
	}
	r.client = configuredClient
}

func (r *ESGTagSelectorResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan models.ESGTagSelectorModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	schemaID := plan.SchemaID.ValueString()
	schema, err := ndoapi.GetSchema(r.client, schemaID)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	parent, err := schema.FindRequired(plan.ParentPath())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	entry, _, err := plan.FindInParent(parent)
	if err != nil {
		response.Diagnostics.AddError("Failed to Read ESG Tag Selectors", err.Error())
		return
	}
	if entry != nil {
		response.Diagnostics.AddError("ESG Tag Selector Already Exists", "Import the existing selector to manage it.")
		return
	}
	_, collectionExists, err := ndoapi.ListField(parent.Object, models.ESGTagSelectorsField, ndoapi.OptionalField)
	if err != nil {
		response.Diagnostics.AddError("Failed to Read ESG Tag Selectors", err.Error())
		return
	}
	collectionPath := parent.PatchPath() + "/" + models.ESGTagSelectorsField
	payload := plan.ToPayload()
	patch := ndoapi.NewPatchPayload("add", collectionPath+"/-", payload)
	if !collectionExists {
		patch = ndoapi.NewPatchPayload("add", collectionPath, []map[string]any{payload})
	}
	patchResponse, err := r.client.PatchbyID(ndoapi.SchemaEndpoint(schemaID), patch)
	if err != nil {
		response.Diagnostics.AddError("Failed to Create ESG Tag Selector", err.Error())
		return
	}
	r.refreshAfterPatch(ctx, plan, patchResponse, &response.State, response.Identity, &response.Diagnostics)
}

func (r *ESGTagSelectorResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state models.ESGTagSelectorModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	schema, err := ndoapi.GetSchema(r.client, state.SchemaID.ValueString())
	if err == nil {
		err = setESGTagSelectorStateFromSchema(ctx, schema, state, &response.State, response.Identity, &response.Diagnostics)
	}
	if err != nil {
		var missing *ndoapi.SchemaPathNotFoundError
		if errors.As(err, &missing) || errors.Is(err, ndoapi.ErrNotFound) {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.AddError(esgTagSelectorDiagnosticTitle(err), err.Error())
	}
}

func (r *ESGTagSelectorResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan, configuration models.ESGTagSelectorModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.Config.Get(ctx, &configuration)...)
	if response.Diagnostics.HasError() {
		return
	}
	schemaID := plan.SchemaID.ValueString()
	schema, err := ndoapi.GetSchema(r.client, schemaID)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	object, patchPath, err := resolveESGTagSelector(schema, plan)
	if err != nil {
		response.Diagnostics.AddError(esgTagSelectorDiagnosticTitle(err), err.Error())
		return
	}
	operations := ndoapi.NewPatchOperations(object, patchPath)
	if !configuration.Description.IsNull() {
		plan.AddPatchOperations(operations)
	}
	if len(operations.Operations()) == 0 {
		if err := setESGTagSelectorResourceState(ctx, plan, object, &response.State, response.Identity, &response.Diagnostics); err != nil {
			response.Diagnostics.AddError("Failed to Decode ESG Tag Selector", err.Error())
		}
		return
	}
	patchResponse, err := operations.Apply(r.client, ndoapi.SchemaEndpoint(schemaID))
	if err != nil {
		response.Diagnostics.AddError("Failed to Update ESG Tag Selector", err.Error())
		return
	}
	r.refreshAfterPatch(ctx, plan, patchResponse, &response.State, response.Identity, &response.Diagnostics)
}

func (r *ESGTagSelectorResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state models.ESGTagSelectorModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	schemaID := state.SchemaID.ValueString()
	schema, err := ndoapi.GetSchema(r.client, schemaID)
	if errors.Is(err, ndoapi.ErrNotFound) {
		response.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	_, patchPath, err := resolveESGTagSelector(schema, state)
	var missing *ndoapi.SchemaPathNotFoundError
	if errors.As(err, &missing) {
		response.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		response.Diagnostics.AddError("Failed to Read ESG Tag Selector", err.Error())
		return
	}
	if _, err := r.client.PatchbyID(ndoapi.SchemaEndpoint(schemaID), ndoapi.NewRemovePatchPayload(patchPath)); err != nil {
		response.Diagnostics.AddError("Failed to Delete ESG Tag Selector", err.Error())
		return
	}
	response.State.RemoveResource(ctx)
}

func (r *ESGTagSelectorResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	var identity models.ESGTagSelectorIdentityModel
	if request.ID != "" {
		parsed, err := models.ParseESGTagSelectorID(request.ID)
		if err != nil {
			response.Diagnostics.AddError("Invalid ESG Tag Selector Import ID", err.Error())
			return
		}
		identity = parsed
	} else {
		response.Diagnostics.Append(request.Identity.Get(ctx, &identity)...)
		if response.Diagnostics.HasError() {
			return
		}
	}
	writeESGTagSelectorIdentity(ctx, identity, &response.State, response.Identity, &response.Diagnostics)
}

func (r *ESGTagSelectorResource) refreshAfterPatch(
	ctx context.Context,
	selector models.ESGTagSelectorModel,
	patchResponse *container.Container,
	state *tfsdk.State,
	identity *tfsdk.ResourceIdentity,
	diagnostics *diag.Diagnostics,
) {
	schemaID := selector.SchemaID.ValueString()
	schema, patchErr := ndoapi.SchemaFromResponse(schemaID, patchResponse)
	if patchErr == nil {
		patchErr = setESGTagSelectorStateFromSchema(ctx, schema, selector, state, identity, diagnostics)
	}
	if patchErr == nil || diagnostics.HasError() {
		return
	}
	schema, readErr := ndoapi.GetSchema(r.client, schemaID)
	if readErr == nil {
		readErr = setESGTagSelectorStateFromSchema(ctx, schema, selector, state, identity, diagnostics)
	}
	if readErr != nil && !diagnostics.HasError() {
		diagnostics.AddError(
			"Failed to Refresh ESG Tag Selector After Apply",
			fmt.Sprintf("The PATCH succeeded, but state could not be refreshed. PATCH response: %s. GET fallback: %s.", patchErr, readErr),
		)
	}
}

func resolveESGTagSelector(schema *ndoapi.Schema, selector models.ESGTagSelectorModel) (map[string]any, string, error) {
	parent, err := schema.FindRequired(selector.ParentPath())
	if err != nil {
		return nil, "", err
	}
	object, patchPath, err := selector.FindInParent(parent)
	if err != nil {
		return nil, "", err
	}
	if object == nil {
		return nil, "", &ndoapi.SchemaPathNotFoundError{
			SchemaID: selector.SchemaID.ValueString(),
			Field:    models.ESGTagSelectorsField,
		}
	}
	return object, patchPath, nil
}

func setESGTagSelectorStateFromSchema(
	ctx context.Context,
	schema *ndoapi.Schema,
	selector models.ESGTagSelectorModel,
	state *tfsdk.State,
	identity *tfsdk.ResourceIdentity,
	diagnostics *diag.Diagnostics,
) error {
	object, _, err := resolveESGTagSelector(schema, selector)
	if err != nil {
		return err
	}
	return setESGTagSelectorResourceState(ctx, selector, object, state, identity, diagnostics)
}

func setESGTagSelectorResourceState(
	ctx context.Context,
	data models.ESGTagSelectorModel,
	object map[string]any,
	state *tfsdk.State,
	identity *tfsdk.ResourceIdentity,
	diagnostics *diag.Diagnostics,
) error {
	decodeErr := data.SetFromNDOObject(object)
	writeESGTagSelectorIdentity(ctx, data.Identity(), state, identity, diagnostics)
	if decodeErr == nil && !diagnostics.HasError() {
		data.ID = types.StringValue(data.Identity().ID())
		diagnostics.Append(state.Set(ctx, &data)...)
	}
	return decodeErr
}

func writeESGTagSelectorIdentity(
	ctx context.Context,
	value models.ESGTagSelectorIdentityModel,
	state *tfsdk.State,
	identity *tfsdk.ResourceIdentity,
	diagnostics *diag.Diagnostics,
) {
	diagnostics.Append(state.SetAttribute(ctx, path.Root("schema_id"), value.SchemaID)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("template_name"), value.TemplateName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("anp_name"), value.ANPName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("esg_name"), value.ESGName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("key"), value.Key)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("operator"), value.Operator)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("value"), value.Value)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("id"), types.StringValue(value.ID()))...)
	if !diagnostics.HasError() && identity != nil {
		diagnostics.Append(identity.Set(ctx, value)...)
	}
}

func esgTagSelectorDiagnosticTitle(err error) string {
	var missing *ndoapi.SchemaPathNotFoundError
	if errors.As(err, &missing) && missing.Field == models.ESGTagSelectorsField {
		return "ESG Tag Selector Not Found"
	}
	return esgDiagnosticTitle(err, "")
}
