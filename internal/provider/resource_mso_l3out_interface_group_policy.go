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

var _ resource.Resource = &L3OutInterfaceGroupPolicyResource{}
var _ resource.ResourceWithIdentity = &L3OutInterfaceGroupPolicyResource{}
var _ resource.ResourceWithImportState = &L3OutInterfaceGroupPolicyResource{}

// Collection indexes must be resolved immediately before a mutation.
type L3OutInterfaceGroupPolicyResource struct {
	client *client.Client
}

func NewL3OutInterfaceGroupPolicyResource() resource.Resource {
	return &L3OutInterfaceGroupPolicyResource{}
}

func init() {
	registerResource("mso_l3out_interface_group_policy", NewL3OutInterfaceGroupPolicyResource)
}

func (r *L3OutInterfaceGroupPolicyResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = fmt.Sprintf("%s%s", request.ProviderTypeName, "_l3out_interface_group_policy")
}

func (r *L3OutInterfaceGroupPolicyResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = models.L3OutInterfaceGroupPolicyResourceIdentitySchema()
}

func (r *L3OutInterfaceGroupPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = models.L3OutInterfaceGroupPolicyResourceSchema()
}

func (r *L3OutInterfaceGroupPolicyResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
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

func (r *L3OutInterfaceGroupPolicyResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan, configuration models.L3OutInterfaceGroupPolicyModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.Config.Get(ctx, &configuration)...)
	if response.Diagnostics.HasError() {
		return
	}
	template, err := ndoapi.GetTemplate(r.client, plan.TemplateID.ValueString())
	if err != nil {
		response.Diagnostics.AddError(l3OutDiagnosticTitle(err, ""), err.Error())
		return
	}
	appendPath, err := template.AppendPath(plan.Path())
	if err != nil {
		response.Diagnostics.AddError(
			l3OutDiagnosticTitle(err, "Failed to Resolve Interface Group Policy Path"),
			err.Error(),
		)
		return
	}
	_, found, err := template.Find(plan.Path())
	if err != nil {
		response.Diagnostics.AddError("Failed to Read L3Out Template", err.Error())
		return
	}
	if found {
		response.Diagnostics.AddError(
			"L3Out Interface Group Policy Already Exists",
			fmt.Sprintf(
				"Interface group policy %q already exists. Import it to manage the existing policy.",
				plan.Name.ValueString(),
			),
		)
		return
	}
	payload := plan.ToPayload(ctx, configuration, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	patchResponse, err := r.client.PatchbyID(
		ndoapi.TemplateEndpoint(plan.TemplateID.ValueString()),
		ndoapi.NewPatchPayload("add", appendPath, payload),
	)
	if err != nil {
		response.Diagnostics.AddError("Failed to Create L3Out Interface Group Policy", err.Error())
		return
	}
	r.refreshState(ctx, plan, patchResponse, true, &response.State, response.Identity, &response.Diagnostics)
}

func (r *L3OutInterfaceGroupPolicyResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state models.L3OutInterfaceGroupPolicyModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	r.refreshState(ctx, state, nil, false, &response.State, response.Identity, &response.Diagnostics)
}

func (r *L3OutInterfaceGroupPolicyResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan, state, configuration models.L3OutInterfaceGroupPolicyModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	response.Diagnostics.Append(request.Config.Get(ctx, &configuration)...)
	if response.Diagnostics.HasError() {
		return
	}
	template, err := ndoapi.GetTemplate(r.client, state.TemplateID.ValueString())
	if err != nil {
		response.Diagnostics.AddError(l3OutDiagnosticTitle(err, ""), err.Error())
		return
	}
	resolved, err := template.FindRequired(state.Path())
	if err != nil {
		response.Diagnostics.AddError(l3OutDiagnosticTitle(err, "L3Out Interface Group Policy Not Found"), err.Error())
		return
	}
	operations := ndoapi.NewPatchOperations(resolved.Object, resolved.PatchPath())
	if err := plan.AddPatchOperations(
		ctx,
		resolved.Object,
		operations,
		configuration,
		state,
		&response.Diagnostics,
	); err != nil {
		response.Diagnostics.AddError("Failed to Read L3Out Interface Group Policy", err.Error())
		return
	}
	if response.Diagnostics.HasError() {
		return
	}
	plan.PreserveAuthenticationKeys(ctx, state.InterfaceGroupPolicyModel, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	// Terraform can change its representation while NDO already has the desired values.
	if len(operations.Operations()) == 0 {
		if err := setL3OutInterfaceGroupPolicyStateFromTemplate(
			ctx, template, plan, &response.State, response.Identity, &response.Diagnostics,
		); err != nil {
			response.Diagnostics.AddError("Failed to Read L3Out Interface Group Policy After Apply", err.Error())
		}
		return
	}
	patchResponse, err := operations.Apply(r.client, ndoapi.TemplateEndpoint(plan.TemplateID.ValueString()))
	if err != nil {
		response.Diagnostics.AddError("Failed to Update L3Out Interface Group Policy", err.Error())
		return
	}
	r.refreshState(ctx, plan, patchResponse, true, &response.State, response.Identity, &response.Diagnostics)
}

func (r *L3OutInterfaceGroupPolicyResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state models.L3OutInterfaceGroupPolicyModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	template, err := ndoapi.GetTemplate(r.client, state.TemplateID.ValueString())
	if err != nil {
		if errors.Is(err, ndoapi.ErrNotFound) {
			response.State.RemoveResource(ctx)
		} else {
			response.Diagnostics.AddError("Failed to Read L3Out Template", err.Error())
		}
		return
	}
	resolved, found, err := template.Find(state.Path())
	if err != nil {
		var missingPath *ndoapi.TemplatePathNotFoundError
		if errors.As(err, &missingPath) {
			response.State.RemoveResource(ctx)
		} else {
			response.Diagnostics.AddError("Failed to Read L3Out Template", err.Error())
		}
		return
	}
	if found {
		if _, err := r.client.PatchbyID(
			ndoapi.TemplateEndpoint(state.TemplateID.ValueString()),
			ndoapi.NewRemovePatchPayload(resolved.PatchPath()),
		); err != nil {
			response.Diagnostics.AddError("Failed to Delete L3Out Interface Group Policy", err.Error())
			return
		}
	}
	response.State.RemoveResource(ctx)
}

func (r *L3OutInterfaceGroupPolicyResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	var identity models.L3OutInterfaceGroupPolicyResourceIdentityModel
	if request.ID != "" {
		parts := strings.SplitN(request.ID, "/", 3)
		if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
			response.Diagnostics.AddError(
				"Invalid L3Out Interface Group Policy Import ID",
				"The import ID must be in the form <template_id>/<l3out_uuid>/<name>.",
			)
			return
		}
		identity = models.L3OutInterfaceGroupPolicyResourceIdentityModel{
			TemplateID: types.StringValue(parts[0]),
			L3OutUUID:  types.StringValue(parts[1]),
			Name:       types.StringValue(parts[2]),
		}
	} else {
		response.Diagnostics.Append(request.Identity.Get(ctx, &identity)...)
		if response.Diagnostics.HasError() {
			return
		}
	}
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("template_id"), identity.TemplateID)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("l3out_uuid"), identity.L3OutUUID)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("name"), identity.Name)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("id"), identity.ID())...)
	response.Diagnostics.Append(response.Identity.Set(ctx, identity)...)
}

// refreshState uses a successful PATCH response before falling back to one GET.
// Read removes missing templates, parent L3Outs and groups from state; after a
// successful PATCH, a missing object is an error and confirmed identity is retained.
func (r *L3OutInterfaceGroupPolicyResource) refreshState(ctx context.Context, previous models.L3OutInterfaceGroupPolicyModel, patchResponse *container.Container, afterPatch bool, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	templateID := previous.TemplateID.ValueString()
	var patchError error
	if afterPatch {
		template, err := ndoapi.TemplateFromResponse(templateID, patchResponse)
		if err == nil {
			err = setL3OutInterfaceGroupPolicyStateFromTemplate(ctx, template, previous, state, identity, diagnostics)
		}
		if diagnostics.HasError() || err == nil {
			return
		}
		patchError = err
	}
	template, err := ndoapi.GetTemplate(r.client, templateID)
	if err == nil {
		err = setL3OutInterfaceGroupPolicyStateFromTemplate(ctx, template, previous, state, identity, diagnostics)
	}
	if diagnostics.HasError() {
		return
	}
	if err == nil {
		if afterPatch {
			tflog.Debug(
				ctx,
				"MSO L3Out Interface Group Policy Resource: Recovered PATCH response with template GET",
				map[string]interface{}{"reason": patchError.Error()},
			)
		}
		return
	}
	if !afterPatch {
		var missingPath *ndoapi.TemplatePathNotFoundError
		if errors.Is(err, ndoapi.ErrNotFound) || errors.As(err, &missingPath) {
			state.RemoveResource(ctx)
			return
		}
		diagnostics.AddError(l3OutDiagnosticTitle(err, ""), err.Error())
		return
	}
	diagnostics.AddError(
		"Failed to Refresh L3Out Interface Group Policy After Apply",
		fmt.Sprintf(
			"%s PATCH response: %s. GET fallback: %s.",
			"The interface group policy PATCH succeeded, but its state could not be refreshed.",
			patchError,
			err,
		),
	)
}

func setL3OutInterfaceGroupPolicyStateFromTemplate(ctx context.Context, template *ndoapi.Template, previous models.L3OutInterfaceGroupPolicyModel, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) error {
	resolved, err := template.FindRequired(previous.Path())
	if err != nil {
		return err
	}
	var data models.L3OutInterfaceGroupPolicyModel
	var modelDiagnostics diag.Diagnostics
	decodeErr := data.SetFromNDOObject(
		ctx,
		previous.TemplateID.ValueString(),
		previous.L3OutUUID.ValueString(),
		resolved.Object,
		previous,
		&modelDiagnostics,
	)
	if decodeErr == nil && modelDiagnostics.HasError() {
		decodeErr = fmt.Errorf("failed to decode interface group policy: %s", modelDiagnostics.Errors()[0].Detail())
	}
	if decodeErr == nil {
		diagnostics.Append(modelDiagnostics...)
	}
	setL3OutInterfaceGroupPolicyState(ctx, data, decodeErr, state, identity, diagnostics)
	return decodeErr
}

// setL3OutInterfaceGroupPolicyState retains identity when optional field decoding fails.
func setL3OutInterfaceGroupPolicyState(ctx context.Context, data models.L3OutInterfaceGroupPolicyModel, decodeErr error, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	if data.TemplateID.IsNull() || data.TemplateID.IsUnknown() || data.TemplateID.ValueString() == "" ||
		data.L3OutUUID.IsNull() || data.L3OutUUID.IsUnknown() || data.L3OutUUID.ValueString() == "" ||
		data.Name.IsNull() || data.Name.IsUnknown() || data.Name.ValueString() == "" {
		return
	}
	diagnostics.Append(state.SetAttribute(ctx, path.Root("template_id"), data.TemplateID)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("l3out_uuid"), data.L3OutUUID)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("name"), data.Name)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("id"), data.ID)...)
	if diagnostics.HasError() {
		return
	}
	if identity != nil {
		diagnostics.Append(identity.Set(ctx, models.L3OutInterfaceGroupPolicyResourceIdentityModel{
			TemplateID: data.TemplateID,
			L3OutUUID:  data.L3OutUUID,
			Name:       data.Name,
		})...)
	}
	if diagnostics.HasError() || decodeErr != nil {
		return
	}
	diagnostics.Append(state.Set(ctx, &data)...)
}
