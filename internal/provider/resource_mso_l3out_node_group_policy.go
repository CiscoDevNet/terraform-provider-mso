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

var _ resource.Resource = &L3OutNodeGroupPolicyResource{}
var _ resource.ResourceWithIdentity = &L3OutNodeGroupPolicyResource{}
var _ resource.ResourceWithImportState = &L3OutNodeGroupPolicyResource{}

type L3OutNodeGroupPolicyResource struct {
	client *client.Client
}

func NewL3OutNodeGroupPolicyResource() resource.Resource {
	return &L3OutNodeGroupPolicyResource{}
}

func init() {
	registerResource("mso_l3out_node_group_policy", NewL3OutNodeGroupPolicyResource)
}

func (r *L3OutNodeGroupPolicyResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = fmt.Sprintf("%s_l3out_node_group_policy", request.ProviderTypeName)
}

func (r *L3OutNodeGroupPolicyResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = models.L3OutNodeGroupPolicyResourceIdentitySchema()
}

func (r *L3OutNodeGroupPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = models.L3OutNodeGroupPolicyResourceSchema()
}

func (r *L3OutNodeGroupPolicyResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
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

func (r *L3OutNodeGroupPolicyResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan, configuration models.L3OutNodeGroupPolicyModel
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
			l3OutDiagnosticTitle(err, "Failed to Resolve Node Group Policy Path"),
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
			"L3Out Node Group Policy Already Exists",
			fmt.Sprintf(
				"Node group policy %q already exists. Import it to manage the existing policy.",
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
		response.Diagnostics.AddError("Failed to Create L3Out Node Group Policy", err.Error())
		return
	}
	r.refreshState(ctx, plan, patchResponse, true, &response.State, response.Identity, &response.Diagnostics)
}

func (r *L3OutNodeGroupPolicyResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state models.L3OutNodeGroupPolicyModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	r.refreshState(ctx, state, nil, false, &response.State, response.Identity, &response.Diagnostics)
}

func (r *L3OutNodeGroupPolicyResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan, state, configuration models.L3OutNodeGroupPolicyModel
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
		response.Diagnostics.AddError(l3OutDiagnosticTitle(err, "L3Out Node Group Policy Not Found"), err.Error())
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
		response.Diagnostics.AddError("Failed to Read L3Out Node Group Policy", err.Error())
		return
	}
	if response.Diagnostics.HasError() {
		return
	}
	plan.PreserveAuthenticationKey(ctx, state.NodeGroupPolicyModel, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	// An explicit clear may change Terraform's representation even when the API
	// attribute is already absent. Save that representation without another GET.
	if len(operations.Operations()) == 0 {
		if err := setNodeGroupStateFromTemplate(
			ctx, template, plan, &response.State, response.Identity, &response.Diagnostics,
		); err != nil {
			response.Diagnostics.AddError("Failed to Read L3Out Node Group Policy After Apply", err.Error())
		}
		return
	}
	patchResponse, err := operations.Apply(r.client, ndoapi.TemplateEndpoint(plan.TemplateID.ValueString()))
	if err != nil {
		response.Diagnostics.AddError("Failed to Update L3Out Node Group Policy", err.Error())
		return
	}
	r.refreshState(ctx, plan, patchResponse, true, &response.State, response.Identity, &response.Diagnostics)
}

func (r *L3OutNodeGroupPolicyResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state models.L3OutNodeGroupPolicyModel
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
		response.Diagnostics.AddError("Failed to Read L3Out Template", err.Error())
		return
	}
	if found {
		if _, err := r.client.PatchbyID(
			ndoapi.TemplateEndpoint(state.TemplateID.ValueString()),
			ndoapi.NewRemovePatchPayload(resolved.PatchPath()),
		); err != nil {
			response.Diagnostics.AddError("Failed to Delete L3Out Node Group Policy", err.Error())
			return
		}
	}
	response.State.RemoveResource(ctx)
}

func (r *L3OutNodeGroupPolicyResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	var identity models.L3OutNodeGroupPolicyResourceIdentityModel
	if request.ID != "" {
		parts := strings.SplitN(request.ID, "/", 3)
		if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
			response.Diagnostics.AddError(
				"Invalid L3Out Node Group Policy Import ID",
				"The import ID must be in the form <template_id>/<l3out_uuid>/<name>.",
			)
			return
		}
		identity = models.L3OutNodeGroupPolicyResourceIdentityModel{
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

// refreshState uses the successful PATCH response after a write, falling back
// to one GET when that response cannot be resolved or decoded. Read uses GET
// directly and removes missing objects from state; absence after PATCH is an
// error. Any identity confirmed before a later decoding error is retained.
func (r *L3OutNodeGroupPolicyResource) refreshState(ctx context.Context, previous models.L3OutNodeGroupPolicyModel, patchResponse *container.Container, afterPatch bool, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	templateID := previous.TemplateID.ValueString()
	var patchError error
	if afterPatch {
		template, err := ndoapi.TemplateFromResponse(templateID, patchResponse)
		if err == nil {
			err = setNodeGroupStateFromTemplate(ctx, template, previous, state, identity, diagnostics)
		}
		if diagnostics.HasError() || err == nil {
			return
		}
		patchError = err
	}

	template, err := ndoapi.GetTemplate(r.client, templateID)
	if err == nil {
		err = setNodeGroupStateFromTemplate(ctx, template, previous, state, identity, diagnostics)
	}
	if diagnostics.HasError() {
		return
	}
	if err == nil {
		if afterPatch {
			tflog.Debug(
				ctx,
				"MSO L3Out Node Group Policy Resource: Recovered PATCH response with template GET",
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
		"Failed to Refresh L3Out Node Group Policy After Apply",
		fmt.Sprintf(
			"The node group PATCH succeeded, but its state could not be refreshed. PATCH response: %s. GET fallback: %s.",
			patchError,
			err,
		),
	)
}

// setNodeGroupStateFromTemplate resolves and decodes one named node group.
// The state writer retains its confirmed identity when optional decoding fails.
func setNodeGroupStateFromTemplate(ctx context.Context, template *ndoapi.Template, previous models.L3OutNodeGroupPolicyModel, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) error {
	resolved, err := template.FindRequired(previous.Path())
	if err != nil {
		return err
	}
	var data models.L3OutNodeGroupPolicyModel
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
		decodeErr = fmt.Errorf("failed to decode node group policy: %s", modelDiagnostics.Errors()[0].Detail())
	}
	if decodeErr == nil {
		diagnostics.Append(modelDiagnostics...)
	}
	setNodeGroupResourceState(ctx, data, decodeErr, state, identity, diagnostics)
	return decodeErr
}

// setNodeGroupResourceState writes identity first, preserving it when the
// optional node-group configuration cannot be fully decoded or written.
func setNodeGroupResourceState(ctx context.Context, data models.L3OutNodeGroupPolicyModel, decodeErr error, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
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
		diagnostics.Append(identity.Set(ctx, models.L3OutNodeGroupPolicyResourceIdentityModel{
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
