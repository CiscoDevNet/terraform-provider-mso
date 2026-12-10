package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/models"
	ndoapi "github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/ciscoecosystem/mso-go-client/container"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &L3OutResource{}
var _ resource.ResourceWithIdentity = &L3OutResource{}
var _ resource.ResourceWithImportState = &L3OutResource{}

func NewL3OutResource() resource.Resource {
	return &L3OutResource{}
}

func init() {
	registerResource("mso_l3out", NewL3OutResource)
}

// L3OutResource manages the aggregate L3Out configuration from
// ndo_l3out_template. Omitted optional attributes and blocks are treated as
// unmanaged so child resources can own those parts independently.
type L3OutResource struct {
	client *client.Client
}

func (r *L3OutResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = fmt.Sprintf("%s_l3out", request.ProviderTypeName)
}

func (r *L3OutResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = models.L3OutResourceIdentitySchema()
}

func (r *L3OutResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = models.L3OutResourceSchema()
}

func (r *L3OutResource) Configure(ctx context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	tflog.Debug(ctx, "MSO L3Out Resource: Beginning Configure")
	if request.ProviderData == nil {
		return
	}

	configuredClient, ok := request.ProviderData.(*client.Client)
	if !ok {
		response.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf(
				"Expected *client.Client, got: %T. Please report this issue to the provider developers.",
				request.ProviderData,
			),
		)
		return
	}

	r.client = configuredClient
	tflog.Debug(ctx, "MSO L3Out Resource: Configure Completed")
}

func (r *L3OutResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	tflog.Debug(ctx, "MSO L3Out Resource: Beginning Create")
	var plan models.L3OutModel
	var configuration models.L3OutModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.Config.Get(ctx, &configuration)...)
	if response.Diagnostics.HasError() {
		return
	}
	appendPath, found, err := plan.Path().AppendPath()
	if err != nil {
		response.Diagnostics.AddError("Failed to Create L3Out", err.Error())
		return
	}
	if !found {
		response.Diagnostics.AddError("Failed to Create L3Out", "Unable to resolve the L3Out collection path.")
		return
	}

	resolvePortChannelInterface := newL3OutPortChannelInterfaceResolver(ctx, r.client, plan.TemplateID.ValueString(), nil)
	payload := plan.ToPayload(ctx, configuration, resolvePortChannelInterface, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	patchResponse, err := r.client.PatchbyID(
		ndoapi.TemplateEndpoint(plan.TemplateID.ValueString()),
		ndoapi.NewPatchPayload("add", appendPath, payload),
	)
	if err != nil {
		response.Diagnostics.AddError("Failed to Create L3Out", err.Error())
		return
	}

	r.refreshState(
		ctx,
		plan,
		"",
		patchResponse,
		true,
		&response.State,
		response.Identity,
		&response.Diagnostics,
	)
	if !response.Diagnostics.HasError() {
		tflog.Debug(
			ctx,
			"MSO L3Out Resource: Create Completed",
			map[string]interface{}{"name": plan.Name.ValueString()},
		)
	}
}

func (r *L3OutResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	tflog.Debug(ctx, "MSO L3Out Resource: Beginning Read")
	var state models.L3OutModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	r.refreshState(
		ctx,
		state,
		state.UUID.ValueString(),
		nil,
		false,
		&response.State,
		response.Identity,
		&response.Diagnostics,
	)
	if !response.Diagnostics.HasError() {
		tflog.Debug(ctx, "MSO L3Out Resource: Read Completed", map[string]interface{}{"name": state.Name.ValueString()})
	}
}

func (r *L3OutResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	tflog.Debug(ctx, "MSO L3Out Resource: Beginning Update")
	var plan models.L3OutModel
	var state models.L3OutModel
	var configuration models.L3OutModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	response.Diagnostics.Append(request.Config.Get(ctx, &configuration)...)
	if response.Diagnostics.HasError() {
		return
	}
	templateID := plan.TemplateID.ValueString()
	template, resolved, found, err := getL3OutTemplateObject(r.client, templateID, state.Path())
	if err != nil {
		response.Diagnostics.AddError(l3OutDiagnosticTitle(err, ""), err.Error())
		return
	}
	if !found {
		// Only triggers when the L3Out is deleted after Terraform's read and before this update.
		// A subsequent Terraform plan should detect the missing object and schedule its recreation.
		response.Diagnostics.AddError(
			"L3Out Not Found",
			fmt.Sprintf(
				"L3Out %q was not found in template %q.",
				state.Name.ValueString(),
				plan.TemplateID.ValueString(),
			),
		)
		return
	}

	resolvePortChannelInterface := newL3OutPortChannelInterfaceResolver(ctx, r.client, templateID, template)
	var current models.L3OutModel
	if err := current.SetFromNDOObject(ctx, templateID, resolved.Object, state, resolvePortChannelInterface); err != nil {
		response.Diagnostics.AddError(l3OutReadDiagnosticTitle(err, true), err.Error())
		return
	}
	operations := models.BuildPatchOperations(
		ctx, resolved, plan, configuration, state, resolvePortChannelInterface, &response.Diagnostics,
	)
	if response.Diagnostics.HasError() {
		return
	}
	plan.PreserveNodeGroupKeys(ctx, state, &response.Diagnostics)
	plan.PreserveInterfaceGroupKeys(ctx, state, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	// NDO may already match the plan while Terraform state still differs, such
	// as null becoming "" for an absent reference. Decode the existing object
	// with the new plan to update state without another API request.
	if len(operations.Operations()) == 0 {
		var data models.L3OutModel
		if err := data.SetFromNDOObject(ctx, templateID, resolved.Object, plan, resolvePortChannelInterface); err != nil {
			response.Diagnostics.AddError("Failed to Read L3Out After Apply", err.Error())
			return
		}
		setL3OutResourceState(ctx, data, nil, &response.State, response.Identity, &response.Diagnostics)
	} else {
		patchResponse, err := operations.Apply(r.client, ndoapi.TemplateEndpoint(plan.TemplateID.ValueString()))
		if err != nil {
			response.Diagnostics.AddError("Failed to Update L3Out", err.Error())
			return
		}
		r.refreshState(
			ctx,
			plan,
			state.UUID.ValueString(),
			patchResponse,
			true,
			&response.State,
			response.Identity,
			&response.Diagnostics,
		)
	}
	if !response.Diagnostics.HasError() {
		tflog.Debug(
			ctx,
			"MSO L3Out Resource: Update Completed",
			map[string]interface{}{"name": plan.Name.ValueString()},
		)
	}
}

func (r *L3OutResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	tflog.Debug(ctx, "MSO L3Out Resource: Beginning Delete")
	var state models.L3OutModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	l3OutTemplate, err := ndoapi.GetTemplate(r.client, state.TemplateID.ValueString())
	if err != nil {
		if errors.Is(err, ndoapi.ErrNotFound) {
			response.State.RemoveResource(ctx)
		} else {
			response.Diagnostics.AddError(l3OutDiagnosticTitle(err, ""), err.Error())
		}
		return
	}

	resolved, found, err := l3OutTemplate.Find(state.Path())
	if err != nil {
		response.Diagnostics.AddError("Failed to Read L3Out Template", err.Error())
		return
	}
	if found {
		if _, err = r.client.PatchbyID(
			ndoapi.TemplateEndpoint(state.TemplateID.ValueString()),
			ndoapi.NewRemovePatchPayload(resolved.PatchPath()),
		); err != nil {
			response.Diagnostics.AddError("Failed to Delete L3Out", err.Error())
			return
		}
	}

	response.State.RemoveResource(ctx)
	tflog.Debug(ctx, "MSO L3Out Resource: Delete Completed", map[string]interface{}{"name": state.Name.ValueString()})
}

func (r *L3OutResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	tflog.Debug(ctx, "MSO L3Out Resource: Beginning Import")
	var templateID, uuid string
	if request.ID != "" {
		parts := strings.SplitN(request.ID, "/", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			response.Diagnostics.AddError(
				"Invalid L3Out Import ID",
				"The import ID must be in the form <template_id>/<l3out_uuid>.",
			)
			return
		}
		templateID = parts[0]
		uuid = parts[1]
	} else {
		var identity models.L3OutResourceIdentityModel
		response.Diagnostics.Append(request.Identity.Get(ctx, &identity)...)
		if response.Diagnostics.HasError() {
			return
		}
		templateID = identity.TemplateID.ValueString()
		uuid = identity.UUID.ValueString()
	}

	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("template_id"), templateID)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("uuid"), uuid)...)
	identity := models.L3OutResourceIdentityModel{
		TemplateID: types.StringValue(templateID),
		UUID:       types.StringValue(uuid),
	}
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("id"), identity.ID())...)
	response.Diagnostics.Append(response.Identity.Set(ctx, identity)...)
	if !response.Diagnostics.HasError() {
		tflog.Debug(
			ctx,
			"MSO L3Out Resource: Import Completed",
			map[string]interface{}{"template_id": templateID, "uuid": uuid},
		)
	}
}

// l3OutDiagnosticTitle maps template and L3Out path errors to a diagnostic
// title. Callers decide whether a missing object should be removed from state.
func l3OutDiagnosticTitle(err error, missingChildTitle string) string {
	if errors.Is(err, ndoapi.ErrNotFound) {
		return "L3Out Template Not Found"
	}
	var pathErr *ndoapi.TemplatePathNotFoundError
	if errors.As(err, &pathErr) {
		if pathErr.Field == "l3outs" {
			return "L3Out Not Found"
		}
		if missingChildTitle != "" {
			return missingChildTitle
		}
	}
	return "Failed to Read L3Out Template"
}

func l3OutReadDiagnosticTitle(err error, found bool) string {
	var resolutionErr *l3OutPortChannelResolutionError
	if errors.As(err, &resolutionErr) {
		return "Failed to Resolve L3Out PC/VPC Interface"
	}
	if found {
		return "Failed to Decode L3Out"
	}
	return l3OutDiagnosticTitle(err, "")
}

func getL3OutResourceModel(
	ctx context.Context,
	msoClient *client.Client,
	templateID string,
	path ndoapi.Path,
	previousL3OutModel models.L3OutModel,
) (models.L3OutModel, ndoapi.ResolvedObject, bool, error) {
	template, resolved, found, err := getL3OutTemplateObject(msoClient, templateID, path)
	if err != nil || !found {
		return models.L3OutModel{}, resolved, found, err
	}
	resolvePortChannelInterface := newL3OutPortChannelInterfaceResolver(ctx, msoClient, templateID, template)
	var data models.L3OutModel
	if err := data.SetFromNDOObject(ctx, templateID, resolved.Object, previousL3OutModel, resolvePortChannelInterface); err != nil {
		return models.L3OutModel{}, resolved, true, err
	}
	return data, resolved, true, nil
}

func getL3OutTemplateObject(
	msoClient *client.Client, templateID string, path ndoapi.Path,
) (*ndoapi.Template, ndoapi.ResolvedObject, bool, error) {
	template, err := ndoapi.GetTemplate(msoClient, templateID)
	if err != nil {
		return nil, ndoapi.ResolvedObject{}, false, err
	}
	resolved, found, err := template.Find(path)
	return template, resolved, found, err
}

type l3OutPortChannelResolutionError struct {
	policyType ndoapi.SitePolicyType
	uuid       string
	cause      error
}

func (err *l3OutPortChannelResolutionError) Error() string {
	return fmt.Sprintf("resolve %s reference %q: %v", err.policyType, err.uuid, err.cause)
}

func (err *l3OutPortChannelResolutionError) Unwrap() error {
	return err.cause
}

func newL3OutPortChannelInterfaceResolver(
	ctx context.Context, msoClient *client.Client, templateID string, template *ndoapi.Template,
) models.L3OutPortChannelInterfaceResolver {
	type reference struct {
		policyType ndoapi.SitePolicyType
		uuid       string
	}
	resolved := make(map[reference]models.SitePortChannelInterfaceModel)
	var siteID string
	return func(policyType ndoapi.SitePolicyType, uuid string) (models.SitePortChannelInterfaceModel, error) {
		key := reference{policyType: policyType, uuid: uuid}
		if portChannelInterface, ok := resolved[key]; ok {
			return portChannelInterface, nil
		}
		if siteID == "" {
			var err error
			if template == nil {
				template, err = ndoapi.GetTemplate(msoClient, templateID)
				if err != nil {
					return models.SitePortChannelInterfaceModel{}, err
				}
			}
			siteID, err = template.L3OutSiteID()
			if err != nil {
				return models.SitePortChannelInterfaceModel{}, err
			}
		}
		object, err := ndoapi.GetSitePolicy(ctx, msoClient, siteID, policyType, uuid)
		var portChannelInterface models.SitePortChannelInterfaceModel
		if err == nil {
			err = portChannelInterface.SetFromNDOObject(policyType, object)
		}
		if err != nil {
			return models.SitePortChannelInterfaceModel{}, &l3OutPortChannelResolutionError{
				policyType: policyType, uuid: uuid, cause: err,
			}
		}
		resolved[key] = portChannelInterface
		return portChannelInterface, nil
	}
}

// refreshState uses a successful PATCH response when afterPatch is true,
// falling back to one GET if the response is missing or cannot be resolved or
// decoded. A missing template or L3Out on that fallback is an error, and any
// confirmed identity is retained. Read (afterPatch=false), including Read after
// import, uses GET directly and removes missing objects from state.
// Update's initial GET and subsequent PATCH are still not atomic.
func (r *L3OutResource) refreshState(ctx context.Context, previousL3OutModel models.L3OutModel, uuid string, patchResponse *container.Container, afterPatch bool, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	templateID := previousL3OutModel.TemplateID.ValueString()
	var patchError error
	if afterPatch {
		l3OutTemplate, err := ndoapi.TemplateFromResponse(templateID, patchResponse)
		if err == nil {
			uuid, _, err = r.setL3OutStateFromTemplate(
				ctx, l3OutTemplate, uuid, previousL3OutModel, state, identity, diagnostics,
			)
		}
		if diagnostics.HasError() || err == nil {
			return
		}
		patchError = err
	}

	l3OutTemplate, templateErr := ndoapi.GetTemplate(r.client, templateID)
	err := templateErr
	var found bool
	if err == nil {
		_, found, err = r.setL3OutStateFromTemplate(
			ctx, l3OutTemplate, uuid, previousL3OutModel, state, identity, diagnostics,
		)
	}
	if diagnostics.HasError() {
		return
	}
	if err == nil {
		if afterPatch {
			tflog.Debug(
				ctx,
				"MSO L3Out Resource: Recovered PATCH response with template GET",
				map[string]interface{}{"reason": patchError.Error()},
			)
		}
		return
	}
	if !afterPatch {
		handleL3OutReadError(ctx, templateErr, err, found, state, diagnostics)
		return
	}
	diagnostics.AddError(
		"Failed to Refresh L3Out After Apply",
		fmt.Sprintf(
			"The L3Out PATCH succeeded, but its state could not be refreshed. PATCH response: %s. GET fallback: %s.",
			patchError,
			err,
		),
	)
}

func handleL3OutReadError(
	ctx context.Context, templateErr, err error, found bool, state *tfsdk.State, diagnostics *diag.Diagnostics,
) {
	var missingPath *ndoapi.TemplatePathNotFoundError
	if errors.Is(templateErr, ndoapi.ErrNotFound) || (!found && errors.As(err, &missingPath)) {
		state.RemoveResource(ctx)
		return
	}
	diagnostics.AddError(l3OutReadDiagnosticTitle(err, found), err.Error())
}

// setL3OutStateFromTemplate resolves and decodes one object. The state writer
// preserves confirmed identity if decoding fails, and the returned UUID pins
// any fallback lookup to the same object.
func (r *L3OutResource) setL3OutStateFromTemplate(
	ctx context.Context,
	l3OutTemplate *ndoapi.Template,
	uuid string,
	previousL3OutModel models.L3OutModel,
	state *tfsdk.State,
	identity *tfsdk.ResourceIdentity,
	diagnostics *diag.Diagnostics,
) (string, bool, error) {
	resolved, err := l3OutTemplate.FindRequired(models.NewL3OutPath(uuid, previousL3OutModel.Name.ValueString()))
	if err != nil {
		return uuid, false, err
	}

	templateID := previousL3OutModel.TemplateID.ValueString()
	var data models.L3OutModel
	resolvePortChannelInterface := newL3OutPortChannelInterfaceResolver(ctx, r.client, templateID, l3OutTemplate)
	decodeErr := data.SetFromNDOObject(ctx, templateID, resolved.Object, previousL3OutModel, resolvePortChannelInterface)
	if uuid == "" {
		uuid = data.UUID.ValueString()
	}
	setL3OutResourceState(ctx, data, decodeErr, state, identity, diagnostics)
	return uuid, true, decodeErr
}

// setL3OutResourceState records confirmed identity first, retaining it if full
// state conversion fails. A partially decoded model supplies identity only.
func setL3OutResourceState(ctx context.Context, data models.L3OutModel, decodeErr error, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics) {
	if data.UUID.IsNull() || data.UUID.IsUnknown() || data.UUID.ValueString() == "" {
		return
	}
	diagnostics.Append(state.SetAttribute(ctx, path.Root("template_id"), data.TemplateID)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("uuid"), data.UUID)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("id"), data.ID)...)
	if diagnostics.HasError() {
		return
	}
	if identity != nil {
		diagnostics.Append(identity.Set(ctx, models.L3OutResourceIdentityModel{
			TemplateID: data.TemplateID,
			UUID:       data.UUID,
		})...)
	}
	if diagnostics.HasError() || decodeErr != nil {
		return
	}
	diagnostics.Append(state.Set(ctx, &data)...)
}
