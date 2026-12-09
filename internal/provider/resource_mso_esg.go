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

var _ resource.Resource = &ESGResource{}
var _ resource.ResourceWithIdentity = &ESGResource{}
var _ resource.ResourceWithImportState = &ESGResource{}

// ESGResource manages one ESG nested in an NDO schema template.
type ESGResource struct {
	client *client.Client
}

func NewESGResource() resource.Resource {
	return &ESGResource{}
}

func init() {
	registerResource("mso_esg", NewESGResource)
}

func (r *ESGResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = fmt.Sprintf("%s_esg", request.ProviderTypeName)
}

func (r *ESGResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = models.ESGIdentitySchema()
}

func (r *ESGResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = models.ESGResourceSchema()
}

func (r *ESGResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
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

func (r *ESGResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan, configuration models.ESGModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.Config.Get(ctx, &configuration)...)
	if response.Diagnostics.HasError() {
		return
	}
	payload := plan.ToPayload(ctx, configuration, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	schemaID := plan.SchemaID.ValueString()
	schemaDocument, err := ndoapi.GetSchema(r.client, schemaID)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	esgPath := plan.Path()
	if _, found, err := schemaDocument.Find(esgPath); err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	} else if found {
		response.Diagnostics.AddError(
			"ESG Already Exists",
			fmt.Sprintf("ESG %q already exists in ANP %q. Import it to manage the existing ESG.", plan.Name.ValueString(), plan.ANPName.ValueString()),
		)
		return
	}
	appendPath, err := schemaDocument.AppendPath(esgPath)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	patchResponse, err := r.client.PatchbyID(
		ndoapi.SchemaEndpoint(schemaID),
		ndoapi.NewPatchPayload("add", appendPath, payload),
	)
	if err != nil {
		response.Diagnostics.AddError("Failed to Create ESG", err.Error())
		return
	}
	r.refreshState(ctx, plan, patchResponse, true, &response.State, response.Identity, &response.Diagnostics)
}

func (r *ESGResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state models.ESGModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	r.refreshState(ctx, state, nil, false, &response.State, response.Identity, &response.Diagnostics)
}

func (r *ESGResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan, state, configuration models.ESGModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	response.Diagnostics.Append(request.Config.Get(ctx, &configuration)...)
	if response.Diagnostics.HasError() {
		return
	}
	schemaID := state.SchemaID.ValueString()
	schemaDocument, err := ndoapi.GetSchema(r.client, schemaID)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	resolved, err := schemaDocument.FindRequired(state.Path())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}

	operations := models.BuildESGPatchOperations(ctx, resolved, plan, configuration, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	// NDO can already match the plan. Save the fetched object without a PATCH
	// or another GET so Terraform can still reconcile its state.
	if len(operations.Operations()) == 0 {
		if err := setESGResourceStateFromNDOObject(ctx, plan, resolved.Object, &response.State, response.Identity, &response.Diagnostics); err != nil {
			response.Diagnostics.AddError("Failed to Read ESG After Apply", err.Error())
		}
		return
	}
	patchResponse, err := operations.Apply(r.client, ndoapi.SchemaEndpoint(schemaID))
	if err != nil {
		response.Diagnostics.AddError("Failed to Update ESG", err.Error())
		return
	}
	r.refreshState(ctx, plan, patchResponse, true, &response.State, response.Identity, &response.Diagnostics)
}

func (r *ESGResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state models.ESGModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	schemaID := state.SchemaID.ValueString()
	schemaDocument, err := ndoapi.GetSchema(r.client, schemaID)
	if err != nil {
		if errors.Is(err, ndoapi.ErrNotFound) {
			response.State.RemoveResource(ctx)
		} else {
			response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		}
		return
	}
	resolved, found, err := schemaDocument.Find(state.Path())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	if found {
		if _, err = r.client.PatchbyID(
			ndoapi.SchemaEndpoint(schemaID),
			ndoapi.NewRemovePatchPayload(resolved.PatchPath()),
		); err != nil {
			response.Diagnostics.AddError("Failed to Delete ESG", err.Error())
			return
		}
	}
	response.State.RemoveResource(ctx)
}

func (r *ESGResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	var identity models.ESGIdentityModel
	if request.ID != "" {
		parts := strings.SplitN(request.ID, "/", 4)
		if len(parts) != 4 || parts[0] == "" || parts[1] == "" || parts[2] == "" || parts[3] == "" {
			response.Diagnostics.AddError("Invalid ESG Import ID", "The import ID must be in the form <schema_id>/<template_name>/<anp_name>/<esg_name>.")
			return
		}
		identity = models.ESGIdentityModel{
			SchemaID:     types.StringValue(parts[0]),
			TemplateName: types.StringValue(parts[1]),
			ANPName:      types.StringValue(parts[2]),
			Name:         types.StringValue(parts[3]),
		}
	} else {
		response.Diagnostics.Append(request.Identity.Get(ctx, &identity)...)
		if response.Diagnostics.HasError() {
			return
		}
	}
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("schema_id"), identity.SchemaID)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("template_name"), identity.TemplateName)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("anp_name"), identity.ANPName)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("name"), identity.Name)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("id"), identity.ID())...)
	if !response.Diagnostics.HasError() && response.Identity != nil {
		response.Diagnostics.Append(response.Identity.Set(ctx, identity)...)
	}
}

// refreshState uses a successful PATCH response after Create or Update, with
// one GET fallback if the response is missing or cannot be decoded. A missing
// ESG after PATCH is an error and any confirmed identity is retained. Read,
// including after import, uses GET directly and removes missing ESGs from state.
func (r *ESGResource) refreshState(ctx context.Context, selector models.ESGModel, patchResponse *container.Container, afterPatch bool, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	schemaID := selector.SchemaID.ValueString()
	var patchError error
	if afterPatch {
		schemaDocument, err := ndoapi.SchemaFromResponse(schemaID, patchResponse)
		if err == nil {
			err = setESGResourceStateFromSchema(ctx, schemaDocument, selector, state, identity, diagnostics)
		}
		if diagnostics.HasError() || err == nil {
			return
		}
		patchError = err
	}

	schemaDocument, err := ndoapi.GetSchema(r.client, schemaID)
	if err == nil {
		err = setESGResourceStateFromSchema(ctx, schemaDocument, selector, state, identity, diagnostics)
	}
	if diagnostics.HasError() {
		return
	}
	if err == nil {
		if afterPatch {
			tflog.Debug(
				ctx,
				"MSO ESG Resource: Recovered PATCH response with schema GET",
				map[string]interface{}{"reason": patchError.Error()},
			)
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
	diagnostics.AddError(
		"Failed to Refresh ESG After Apply",
		fmt.Sprintf("The ESG PATCH succeeded, but its state could not be refreshed. PATCH response: %s. GET fallback: %s.", patchError, err),
	)
}

func setESGResourceStateFromSchema(ctx context.Context, schemaDocument *ndoapi.Schema, selector models.ESGModel, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) error {
	resolved, err := schemaDocument.FindRequired(selector.Path())
	if err != nil {
		return err
	}
	return setESGResourceStateFromNDOObject(ctx, selector, resolved.Object, state, identity, diagnostics)
}

func setESGResourceStateFromNDOObject(ctx context.Context, selector models.ESGModel, object map[string]any, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) error {
	var data models.ESGModel
	decodeErr := data.SetFromNDOObject(
		ctx, selector.SchemaID.ValueString(), selector.TemplateName.ValueString(), selector.ANPName.ValueString(), object,
	)
	setESGResourceState(ctx, data, decodeErr, state, identity, diagnostics)
	return decodeErr
}

// setESGResourceState retains confirmed identity if the rest of the ESG cannot
// be decoded. Only a fully decoded model is written as complete state.
func setESGResourceState(ctx context.Context, data models.ESGModel, decodeErr error, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	if data.Name.ValueString() == "" {
		return
	}
	diagnostics.Append(state.SetAttribute(ctx, path.Root("schema_id"), data.SchemaID)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("template_name"), data.TemplateName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("anp_name"), data.ANPName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("name"), data.Name)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("id"), data.ID)...)
	if diagnostics.HasError() {
		return
	}
	if identity != nil {
		diagnostics.Append(identity.Set(ctx, data.Identity())...)
	}
	if diagnostics.HasError() || decodeErr != nil {
		return
	}
	diagnostics.Append(state.Set(ctx, &data)...)
}

// esgDiagnosticTitle distinguishes a missing schema or child from a malformed
// response. Resource readers decide which missing paths to remove from state.
func esgDiagnosticTitle(err error, missingChildTitle string) string {
	if errors.Is(err, ndoapi.ErrNotFound) {
		return "ESG Schema Not Found"
	}
	var missingPath *ndoapi.SchemaPathNotFoundError
	if errors.As(err, &missingPath) {
		switch missingPath.Field {
		case "templates":
			return "ESG Template Not Found"
		case "anps":
			return "ESG ANP Not Found"
		case "esgs":
			return "ESG Not Found"
		case "tagAnnotations":
			if missingChildTitle != "" {
				return missingChildTitle
			}
			return "ESG Annotation Not Found"
		}
	}
	return "Failed to Read ESG Schema"
}
