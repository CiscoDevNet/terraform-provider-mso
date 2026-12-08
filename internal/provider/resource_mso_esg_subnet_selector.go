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
)

var (
	_ resource.Resource                = &ESGSubnetSelectorResource{}
	_ resource.ResourceWithConfigure   = &ESGSubnetSelectorResource{}
	_ resource.ResourceWithImportState = &ESGSubnetSelectorResource{}
	_ resource.ResourceWithIdentity    = &ESGSubnetSelectorResource{}
)

type ESGSubnetSelectorResource struct {
	kind   models.ESGSubnetSelectorKind
	client *client.Client
}

func NewESGSubnetSelectorResource() resource.Resource {
	return &ESGSubnetSelectorResource{kind: models.ESGSubnetSelectorInternal}
}

func init() {
	registerResource("mso_esg_subnet_selector", NewESGSubnetSelectorResource)
}

func subnetSelectorTypeName(kind models.ESGSubnetSelectorKind) string {
	if kind == models.ESGSubnetSelectorExternal {
		return "esg_external_subnet_selector"
	}
	return "esg_subnet_selector"
}

func esgSubnetSelectorDiagnosticTitle(err error, kind models.ESGSubnetSelectorKind) string {
	var missingPath *ndoapi.SchemaPathNotFoundError
	if errors.As(err, &missingPath) && missingPath.Field == kind.Collection() {
		return "ESG Subnet Selector Not Found"
	}
	return esgDiagnosticTitle(err, "")
}

func (selector *ESGSubnetSelectorResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_" + subnetSelectorTypeName(selector.kind)
}

func (selector *ESGSubnetSelectorResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = models.ESGSubnetSelectorResourceSchema(selector.kind)
}

func (selector *ESGSubnetSelectorResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = models.ESGSubnetSelectorIdentitySchema()
}

func (selector *ESGSubnetSelectorResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	configuredClient, ok := request.ProviderData.(*client.Client)
	if !ok {
		response.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *client.Client, got %T", request.ProviderData))
		return
	}
	selector.client = configuredClient
}

type subnetSelectorTerraformSource interface {
	Get(context.Context, any) diag.Diagnostics
}

func getESGSubnetSelector(
	ctx context.Context,
	source subnetSelectorTerraformSource,
	kind models.ESGSubnetSelectorKind,
	diagnostics *diag.Diagnostics,
) models.ESGExternalSubnetSelectorModel {
	var model models.ESGExternalSubnetSelectorModel
	if kind == models.ESGSubnetSelectorExternal {
		diagnostics.Append(source.Get(ctx, &model)...)
	} else {
		diagnostics.Append(source.Get(ctx, &model.ESGSubnetSelectorModel)...)
	}
	return model
}

func setESGSubnetSelector(
	ctx context.Context, state *tfsdk.State, model models.ESGExternalSubnetSelectorModel, kind models.ESGSubnetSelectorKind,
) diag.Diagnostics {
	if kind == models.ESGSubnetSelectorExternal {
		return state.Set(ctx, &model)
	}
	return state.Set(ctx, &model.ESGSubnetSelectorModel)
}

func (selector *ESGSubnetSelectorResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	model := getESGSubnetSelector(ctx, request.Plan, selector.kind, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	identity := model.ESGSubnetSelectorIdentity
	schemaID := identity.SchemaID.ValueString()
	schemaDocument, err := ndoapi.GetSchema(selector.client, schemaID)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	parent, err := schemaDocument.FindRequired(identity.ParentPath())
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	if _, found, err := schemaDocument.Find(identity.Path(selector.kind)); err != nil {
		response.Diagnostics.AddError("Failed to Read ESG Subnet Selector", err.Error())
		return
	} else if found {
		response.Diagnostics.AddError("ESG Subnet Selector Already Exists",
			fmt.Sprintf("Selector IP %q already exists on ESG %q. Import it to manage the existing selector.", identity.IP.ValueString(), identity.ESGName.ValueString()))
		return
	}
	operations := ndoapi.NewPatchOperations(parent.Object, parent.PatchPath())
	_, hasCollection, err := ndoapi.ListField(parent.Object, selector.kind.Collection(), ndoapi.OptionalField)
	if err != nil {
		response.Diagnostics.AddError("Failed to Read ESG Subnet Selectors", err.Error())
		return
	}
	payload := model.Entry().ToPayload(selector.kind)
	if hasCollection {
		appendPath, err := schemaDocument.AppendPath(identity.Path(selector.kind))
		if err != nil {
			response.Diagnostics.AddError("Failed to Resolve ESG Subnet Selector Path", err.Error())
			return
		}
		operations.Append(ndoapi.NewPatchPayload("add", appendPath, payload))
	} else {
		operations.Set(selector.kind.Collection(), []map[string]any{payload})
	}
	patchResponse, err := operations.Apply(selector.client, ndoapi.SchemaEndpoint(schemaID))
	if err != nil {
		response.Diagnostics.AddError("Failed to Create ESG Subnet Selector", err.Error())
		return
	}
	selector.refreshAfterPatch(ctx, identity, patchResponse, &response.State, response.Identity, &response.Diagnostics)
}

func (selector *ESGSubnetSelectorResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	model := getESGSubnetSelector(ctx, request.State, selector.kind, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	identity := model.ESGSubnetSelectorIdentity
	schemaDocument, err := ndoapi.GetSchema(selector.client, identity.SchemaID.ValueString())
	if err == nil {
		err = selector.readFromSchema(ctx, schemaDocument, identity, &response.State, response.Identity, &response.Diagnostics)
	}
	var missingPath *ndoapi.SchemaPathNotFoundError
	if errors.Is(err, ndoapi.ErrNotFound) || errors.As(err, &missingPath) {
		response.State.RemoveResource(ctx)
		return
	}
	if err != nil && !response.Diagnostics.HasError() {
		response.Diagnostics.AddError("Failed to Read ESG Subnet Selector", err.Error())
	}
}

func (selector *ESGSubnetSelectorResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	model := getESGSubnetSelector(ctx, request.Plan, selector.kind, &response.Diagnostics)
	configuration := getESGSubnetSelector(ctx, request.Config, selector.kind, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	identity := model.ESGSubnetSelectorIdentity
	schemaID := identity.SchemaID.ValueString()
	schemaDocument, err := ndoapi.GetSchema(selector.client, schemaID)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	resolved, err := schemaDocument.FindRequired(identity.Path(selector.kind))
	if err != nil {
		response.Diagnostics.AddError(esgSubnetSelectorDiagnosticTitle(err, selector.kind), err.Error())
		return
	}
	operations := ndoapi.NewPatchOperations(resolved.Object, resolved.PatchPath())
	model.Entry().AddPatchOperations(selector.kind, configuration.Entry(), operations)
	if len(operations.Operations()) == 0 {
		if err := selector.readFromSchema(ctx, schemaDocument, identity, &response.State, response.Identity, &response.Diagnostics); err != nil {
			response.Diagnostics.AddError("Failed to Read ESG Subnet Selector After Apply", err.Error())
		}
		return
	}
	patchResponse, err := operations.Apply(selector.client, ndoapi.SchemaEndpoint(schemaID))
	if err != nil {
		response.Diagnostics.AddError("Failed to Update ESG Subnet Selector", err.Error())
		return
	}
	selector.refreshAfterPatch(ctx, identity, patchResponse, &response.State, response.Identity, &response.Diagnostics)
}

func (selector *ESGSubnetSelectorResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	model := getESGSubnetSelector(ctx, request.State, selector.kind, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	identity := model.ESGSubnetSelectorIdentity
	schemaID := identity.SchemaID.ValueString()
	schemaDocument, err := ndoapi.GetSchema(selector.client, schemaID)
	if errors.Is(err, ndoapi.ErrNotFound) {
		response.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	resolved, found, err := schemaDocument.Find(identity.Path(selector.kind))
	if err != nil {
		response.Diagnostics.AddError("Failed to Read ESG Subnet Selector", err.Error())
		return
	}
	if found {
		_, err := selector.client.PatchbyID(ndoapi.SchemaEndpoint(schemaID), ndoapi.NewRemovePatchPayload(resolved.PatchPath()))
		if err != nil {
			response.Diagnostics.AddError("Failed to Delete ESG Subnet Selector", err.Error())
			return
		}
	}
	response.State.RemoveResource(ctx)
}

func (selector *ESGSubnetSelectorResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	var identity models.ESGSubnetSelectorIdentity
	if request.ID != "" {
		parts := strings.SplitN(request.ID, "/", 5)
		if len(parts) != 5 || parts[0] == "" || parts[1] == "" || parts[2] == "" || parts[3] == "" || parts[4] == "" {
			response.Diagnostics.AddError("Invalid ESG Subnet Selector Import ID",
				"The import ID must have the form <schema_id>/<template_name>/<anp_name>/<esg_name>/<ip>.")
			return
		}
		identity = models.ESGSubnetSelectorIdentity{
			SchemaID: types.StringValue(parts[0]), TemplateName: types.StringValue(parts[1]),
			ANPName: types.StringValue(parts[2]), ESGName: types.StringValue(parts[3]), IP: types.StringValue(parts[4]),
		}
	} else {
		response.Diagnostics.Append(request.Identity.Get(ctx, &identity)...)
		if response.Diagnostics.HasError() {
			return
		}
	}
	setESGSubnetSelectorIdentity(ctx, identity, &response.State, response.Identity, &response.Diagnostics)
}

func setESGSubnetSelectorIdentity(
	ctx context.Context, identity models.ESGSubnetSelectorIdentity, state *tfsdk.State,
	resourceIdentity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics,
) {
	diagnostics.Append(state.SetAttribute(ctx, path.Root("schema_id"), identity.SchemaID)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("template_name"), identity.TemplateName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("anp_name"), identity.ANPName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("esg_name"), identity.ESGName)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("ip"), identity.IP)...)
	diagnostics.Append(state.SetAttribute(ctx, path.Root("id"), types.StringValue(identity.ID()))...)
	if !diagnostics.HasError() && resourceIdentity != nil {
		diagnostics.Append(resourceIdentity.Set(ctx, identity)...)
	}
}

func (selector *ESGSubnetSelectorResource) refreshAfterPatch(
	ctx context.Context, identity models.ESGSubnetSelectorIdentity, patchResponse *container.Container,
	state *tfsdk.State, resourceIdentity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics,
) {
	schemaID := identity.SchemaID.ValueString()
	schemaDocument, patchErr := ndoapi.SchemaFromResponse(schemaID, patchResponse)
	if patchErr == nil {
		patchErr = selector.readFromSchema(ctx, schemaDocument, identity, state, resourceIdentity, diagnostics)
	}
	if patchErr == nil || diagnostics.HasError() {
		return
	}
	schemaDocument, fetchErr := ndoapi.GetSchema(selector.client, schemaID)
	if fetchErr == nil {
		fetchErr = selector.readFromSchema(ctx, schemaDocument, identity, state, resourceIdentity, diagnostics)
	}
	if fetchErr != nil && !diagnostics.HasError() {
		diagnostics.AddError("Failed to Refresh ESG Subnet Selector After Apply",
			fmt.Sprintf("The PATCH succeeded, but state could not be refreshed. PATCH response: %s. GET fallback: %s.", patchErr, fetchErr))
	}
}

func (selector *ESGSubnetSelectorResource) readFromSchema(
	ctx context.Context, schemaDocument *ndoapi.Schema, identity models.ESGSubnetSelectorIdentity,
	state *tfsdk.State, resourceIdentity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics,
) error {
	resolved, err := schemaDocument.FindRequired(identity.Path(selector.kind))
	if err != nil {
		return err
	}
	var data models.ESGExternalSubnetSelectorModel
	decodeErr := data.SetFromNDOObject(identity, selector.kind, resolved.Object)
	if !data.IP.IsNull() {
		setESGSubnetSelectorIdentity(ctx, data.ESGSubnetSelectorIdentity, state, resourceIdentity, diagnostics)
	}
	if !diagnostics.HasError() && decodeErr == nil {
		diagnostics.Append(setESGSubnetSelector(ctx, state, data, selector.kind)...)
	}
	return decodeErr
}
