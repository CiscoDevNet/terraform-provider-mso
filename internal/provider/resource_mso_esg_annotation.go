package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/ciscoecosystem/mso-go-client/container"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &ESGAnnotationResource{}
var _ resource.ResourceWithIdentity = &ESGAnnotationResource{}
var _ resource.ResourceWithImportState = &ESGAnnotationResource{}

type ESGAnnotationResource struct {
	client *client.Client
}

func NewESGAnnotationResource() resource.Resource {
	return &ESGAnnotationResource{}
}

func init() {
	registerResource("mso_esg_annotation", NewESGAnnotationResource)
}

func (r *ESGAnnotationResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = fmt.Sprintf("%s_esg_annotation", request.ProviderTypeName)
}

func (r *ESGAnnotationResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = models.ESGAnnotationIdentitySchema()
}

func (r *ESGAnnotationResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = models.ESGAnnotationResourceSchema()
}

func (r *ESGAnnotationResource) Configure(ctx context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	configuredClient, ok := request.ProviderData.(*client.Client)
	if !ok {
		response.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *client.Client, got %T", request.ProviderData))
		return
	}
	r.client = configuredClient
	tflog.Debug(ctx, "MSO ESG Annotation Resource: Configure Completed")
}

func (r *ESGAnnotationResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan models.ESGAnnotationModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	schemaID := plan.SchemaID.ValueString()
	schemaDocument, err := ndoapi.GetSchema(r.client, schemaID)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	esgObject, err := schemaDocument.FindRequired(models.ESGPath(plan.TemplateName.ValueString(), plan.ANPName.ValueString(), plan.ESGName.ValueString()))
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	if _, found, err := schemaDocument.Find(plan.Path()); err != nil {
		response.Diagnostics.AddError("Failed to Read ESG Schema", err.Error())
		return
	} else if found {
		response.Diagnostics.AddError("ESG Annotation Already Exists", fmt.Sprintf("Annotation key %q already exists on ESG %q. Import it to manage the existing annotation.", plan.Key.ValueString(), plan.ESGName.ValueString()))
		return
	}
	annotationPayload := plan.AnnotationModel.ToPayload()
	_, annotationsExist, err := ndoapi.ListField(esgObject.Object, "tagAnnotations", ndoapi.OptionalField)
	if err != nil {
		response.Diagnostics.AddError("Failed to Read ESG Annotations", err.Error())
		return
	}
	var patch *ndoapi.PatchPayload
	if annotationsExist {
		appendPath, err := schemaDocument.AppendPath(plan.Path())
		if err != nil {
			response.Diagnostics.AddError(esgDiagnosticTitle(err, "Failed to Resolve ESG Annotation Path"), err.Error())
			return
		}
		patch = ndoapi.NewPatchPayload("add", appendPath, annotationPayload)
	} else {
		// NDO may return a missing or null tagAnnotations field. In that case
		// JSON Patch cannot append to /-, so initialize the collection with add.
		patch = ndoapi.NewPatchPayload("add", esgObject.PatchPath()+"/tagAnnotations", []map[string]any{annotationPayload})
	}
	patchResponse, err := r.client.PatchbyID(ndoapi.SchemaEndpoint(schemaID), patch)
	if err != nil {
		response.Diagnostics.AddError("Failed to Create ESG Annotation", err.Error())
		return
	}
	r.refreshState(ctx, plan, patchResponse, true, &response.State, response.Identity, &response.Diagnostics)
}

func (r *ESGAnnotationResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state models.ESGAnnotationModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	r.refreshState(ctx, state, nil, false, &response.State, response.Identity, &response.Diagnostics)
}

func (r *ESGAnnotationResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan, state models.ESGAnnotationModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	schemaDocument, err := ndoapi.GetSchema(r.client, state.SchemaID.ValueString())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	resolved, err := schemaDocument.FindRequired(state.Path())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, "ESG Annotation Not Found"), err.Error())
		return
	}
	operations := ndoapi.NewPatchOperations(resolved.Object, resolved.PatchPath())
	plan.AnnotationModel.AddPatchOperations(operations)
	if len(operations.Operations()) == 0 {
		var data models.ESGAnnotationModel
		decodeErr := data.SetFromNDOObject(plan.SchemaID.ValueString(), plan.TemplateName.ValueString(), plan.ANPName.ValueString(), plan.ESGName.ValueString(), resolved.Object)
		setESGAnnotationResourceState(ctx, data, decodeErr, &response.State, response.Identity, &response.Diagnostics)
		if decodeErr != nil {
			response.Diagnostics.AddError("Failed to Read ESG Annotation After Apply", decodeErr.Error())
		}
		return
	}
	patchResponse, err := operations.Apply(r.client, ndoapi.SchemaEndpoint(plan.SchemaID.ValueString()))
	if err != nil {
		response.Diagnostics.AddError("Failed to Update ESG Annotation", err.Error())
		return
	}
	r.refreshState(ctx, plan, patchResponse, true, &response.State, response.Identity, &response.Diagnostics)
}

func (r *ESGAnnotationResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state models.ESGAnnotationModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	schemaDocument, err := ndoapi.GetSchema(r.client, state.SchemaID.ValueString())
	if err != nil {
		if errors.Is(err, ndoapi.ErrNotFound) {
			response.State.RemoveResource(ctx)
		} else {
			response.Diagnostics.AddError("Failed to Read ESG Schema", err.Error())
		}
		return
	}
	resolved, found, err := schemaDocument.Find(state.Path())
	if err != nil {
		response.Diagnostics.AddError("Failed to Read ESG Schema", err.Error())
		return
	}
	if found {
		if _, err := r.client.PatchbyID(ndoapi.SchemaEndpoint(state.SchemaID.ValueString()), ndoapi.NewRemovePatchPayload(resolved.PatchPath())); err != nil {
			response.Diagnostics.AddError("Failed to Delete ESG Annotation", err.Error())
			return
		}
	}
	response.State.RemoveResource(ctx)
}

func (r *ESGAnnotationResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	var identity models.ESGAnnotationIdentityModel
	if request.ID != "" {
		parts := strings.SplitN(request.ID, "/", 5)
		if len(parts) != 5 || parts[0] == "" || parts[1] == "" || parts[2] == "" || parts[3] == "" || parts[4] == "" {
			response.Diagnostics.AddError("Invalid ESG Annotation Import ID", "The import ID must be in the form <schema_id>/<template_name>/<anp_name>/<esg_name>/<key>.")
			return
		}
		identity = models.ESGAnnotationIdentityModel{SchemaID: types.StringValue(parts[0]), TemplateName: types.StringValue(parts[1]), ANPName: types.StringValue(parts[2]), ESGName: types.StringValue(parts[3]), Key: types.StringValue(parts[4])}
	} else {
		response.Diagnostics.Append(request.Identity.Get(ctx, &identity)...)
		if response.Diagnostics.HasError() {
			return
		}
	}
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("schema_id"), identity.SchemaID)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("template_name"), identity.TemplateName)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("anp_name"), identity.ANPName)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("esg_name"), identity.ESGName)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("key"), identity.Key)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("id"), identity.ID())...)
	response.Diagnostics.Append(response.Identity.Set(ctx, identity)...)
}

// refreshState uses a successful PATCH response after Create or Update, with
// one GET fallback if the response is missing or cannot be decoded. A missing
// annotation after PATCH is an error. Read removes missing objects from state.
func (r *ESGAnnotationResource) refreshState(ctx context.Context, selector models.ESGAnnotationModel, patchResponse *container.Container, afterPatch bool, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	schemaID := selector.SchemaID.ValueString()
	var patchError error
	if afterPatch {
		schemaDocument, err := ndoapi.SchemaFromResponse(schemaID, patchResponse)
		if err == nil {
			err = setESGAnnotationStateFromSchema(ctx, schemaDocument, selector, state, identity, diagnostics)
		}
		if diagnostics.HasError() || err == nil {
			return
		}
		patchError = err
	}
	schemaDocument, err := ndoapi.GetSchema(r.client, schemaID)
	if err == nil {
		err = setESGAnnotationStateFromSchema(ctx, schemaDocument, selector, state, identity, diagnostics)
	}
	if diagnostics.HasError() {
		return
	}
	if err == nil {
		if afterPatch {
			tflog.Debug(ctx, "MSO ESG Annotation Resource: Recovered PATCH response with schema GET", map[string]interface{}{"reason": patchError.Error()})
		}
		return
	}
	if !afterPatch {
		var missingPath *ndoapi.SchemaPathNotFoundError
		if errors.Is(err, ndoapi.ErrNotFound) || errors.As(err, &missingPath) {
			state.RemoveResource(ctx)
			return
		}
		diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	diagnostics.AddError("Failed to Refresh ESG Annotation After Apply", fmt.Sprintf("The annotation PATCH succeeded, but its state could not be refreshed. PATCH response: %s. GET fallback: %s.", patchError, err))
}

func setESGAnnotationStateFromSchema(ctx context.Context, schemaDocument *ndoapi.Schema, selector models.ESGAnnotationModel, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) error {
	resolved, err := schemaDocument.FindRequired(selector.Path())
	if err != nil {
		return err
	}
	var data models.ESGAnnotationModel
	decodeErr := data.SetFromNDOObject(selector.SchemaID.ValueString(), selector.TemplateName.ValueString(), selector.ANPName.ValueString(), selector.ESGName.ValueString(), resolved.Object)
	setESGAnnotationResourceState(ctx, data, decodeErr, state, identity, diagnostics)
	return decodeErr
}

func setESGAnnotationResourceState(ctx context.Context, data models.ESGAnnotationModel, decodeErr error, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	if data.Key.IsNull() || data.Key.IsUnknown() || data.Key.ValueString() == "" {
		return
	}
	diagnostics.Append(state.SetAttribute(ctx, path.Root("schema_id"), data.SchemaID)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("template_name"), data.TemplateName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("anp_name"), data.ANPName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("esg_name"), data.ESGName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("key"), data.Key)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("id"), data.ID)...)
	if diagnostics.HasError() {
		return
	}
	if identity != nil {
		diagnostics.Append(identity.Set(ctx, models.ESGAnnotationIdentityModel{SchemaID: data.SchemaID, TemplateName: data.TemplateName, ANPName: data.ANPName, ESGName: data.ESGName, Key: data.Key})...)
	}
	if diagnostics.HasError() || decodeErr != nil {
		return
	}
	diagnostics.Append(state.Set(ctx, &data)...)
}
