package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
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

var _ resource.ResourceWithConfigure = &esgContractResource{}
var _ resource.ResourceWithIdentity = &esgContractResource{}
var _ resource.ResourceWithImportState = &esgContractResource{}
var _ resource.ResourceWithModifyPlan = &esgContractResource{}

type esgContractResource struct {
	client   *client.Client
	kind     models.ESGContractKind
	typeName string
}

func NewESGContractResource() resource.Resource {
	return &esgContractResource{kind: models.ESGContractRelationship, typeName: "esg_contract"}
}

func init() {
	registerResource("mso_esg_contract", NewESGContractResource)
}

func (r *esgContractResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_" + r.typeName
}

func (r *esgContractResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = models.ESGContractResourceSchema(r.kind)
}

func (r *esgContractResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = models.ESGContractIdentitySchema(r.kind)
}

func (r *esgContractResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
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

func (r *esgContractResource) ModifyPlan(ctx context.Context, request resource.ModifyPlanRequest, response *resource.ModifyPlanResponse) {
	if request.Plan.Raw.IsNull() {
		return
	}
	var plan, config models.ESGContractModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}
	plannedContract, diagnostics := plan.ContractWithPlannedScope(config.Contract, r.kind)
	response.Diagnostics.Append(diagnostics...)
	plan.Contract = plannedContract
	response.Diagnostics.Append(response.Plan.SetAttribute(ctx, path.Root("contract"), plan.Contract)...)
	if response.Diagnostics.HasError() || request.State.Raw.IsNull() {
		return
	}
	var prior models.ESGContractModel
	response.Diagnostics.Append(request.State.Get(ctx, &prior)...)
	if response.Diagnostics.HasError() {
		return
	}
	if !plan.Contract.Equal(prior.Contract) {
		response.RequiresReplace = append(response.RequiresReplace, path.Root("contract"))
	}
}

func (r *esgContractResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan models.ESGContractModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	entry, err := plan.Entry(r.kind)
	if err != nil {
		response.Diagnostics.AddAttributeError(path.Root("contract"), "Invalid "+r.kind.Title(), err.Error())
		return
	}
	parent, err := getESGContractParent(r.client, plan)
	if err != nil {
		response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	if _, found, err := models.FindESGContractEntry(parent.Object, r.kind, entry); err != nil {
		response.Diagnostics.AddError("Failed to Read "+r.kind.Title()+" Collection", err.Error())
		return
	} else if found {
		response.Diagnostics.AddError(r.kind.Title()+" Already Exists", "Import the existing contract entry before managing it.")
		return
	}
	collectionPath := parent.PatchPath() + "/" + string(r.kind)
	_, exists, err := ndoapi.ListField(parent.Object, string(r.kind), ndoapi.OptionalField)
	if err != nil {
		response.Diagnostics.AddError("Failed to Read "+r.kind.Title()+" Collection", err.Error())
		return
	}
	var patch *ndoapi.PatchPayload
	if exists {
		patch = ndoapi.NewPatchPayload("add", collectionPath+"/-", entry.Payload(r.kind))
	} else {
		patch = ndoapi.NewPatchPayload("add", collectionPath, []map[string]any{entry.Payload(r.kind)})
	}
	result, err := r.client.PatchbyID(ndoapi.SchemaEndpoint(plan.SchemaID.ValueString()), patch)
	if err != nil {
		response.Diagnostics.AddError("Failed to Create "+r.kind.Title(), err.Error())
		return
	}
	r.refresh(ctx, plan, result, true, &response.State, response.Identity, &response.Diagnostics)
}

func (r *esgContractResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state models.ESGContractModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	r.refresh(ctx, state, nil, false, &response.State, response.Identity, &response.Diagnostics)
}

func (r *esgContractResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	// All settable attributes are identity fields. Equivalent locator values
	// can still produce a Terraform update without any NDO change.
	var plan models.ESGContractModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	r.refresh(ctx, plan, nil, true, &response.State, response.Identity, &response.Diagnostics)
}

func (r *esgContractResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state models.ESGContractModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	entry, err := state.Entry(r.kind)
	if err != nil {
		response.Diagnostics.AddAttributeError(path.Root("contract"), "Invalid "+r.kind.Title(), err.Error())
		return
	}
	parent, err := getESGContractParent(r.client, state)
	if err != nil {
		if !isMissingESGContractParent(err) {
			response.Diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		}
		return
	}
	index, found, err := models.FindESGContractEntry(parent.Object, r.kind, entry)
	if err != nil {
		response.Diagnostics.AddError("Failed to Read "+r.kind.Title()+" Collection", err.Error())
		return
	}
	if found {
		entryPath := parent.PatchPath() + "/" + string(r.kind) + "/" + strconv.Itoa(index)
		if _, err := r.client.PatchbyID(ndoapi.SchemaEndpoint(state.SchemaID.ValueString()), ndoapi.NewRemovePatchPayload(entryPath)); err != nil {
			response.Diagnostics.AddError("Failed to Delete "+r.kind.Title(), err.Error())
		}
	}
}

func (r *esgContractResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	var identity models.ESGContractIdentityModel
	if request.ID != "" {
		var err error
		identity, err = parseESGContractImportID(request.ID, r.kind)
		if err != nil {
			response.Diagnostics.AddError("Invalid "+r.kind.Title()+" Import ID", err.Error())
			return
		}
	} else if r.kind.HasRelationshipType() {
		response.Diagnostics.Append(request.Identity.Get(ctx, &identity)...)
	} else {
		response.Diagnostics.Append(request.Identity.Get(ctx, &identity.ESGContractTargetIdentityModel)...)
	}
	if response.Diagnostics.HasError() {
		return
	}
	data, diagnostics := identity.Model(r.kind)
	response.Diagnostics.Append(diagnostics...)
	if response.Diagnostics.HasError() {
		return
	}
	if _, err := data.Entry(r.kind); err != nil {
		response.Diagnostics.AddError("Invalid "+r.kind.Title()+" Import Identity", err.Error())
		return
	}
	setESGContractState(ctx, data, identity, r.kind, &response.State, response.Identity, &response.Diagnostics)
}

func parseESGContractImportID(id string, kind models.ESGContractKind) (models.ESGContractIdentityModel, error) {
	format := "<schema_id>/<template_name>/<anp_name>/<esg_name>/<contract_schema_id>/<contract_template_name>/"
	count := 7
	if kind.HasRelationshipType() {
		format += "<relationship_type>/"
		count++
	}
	format += "<contract_name>"
	parts := strings.SplitN(id, "/", count)
	if len(parts) != count {
		return models.ESGContractIdentityModel{}, fmt.Errorf("the import ID must have the form %s", format)
	}
	for _, part := range parts {
		if part == "" {
			return models.ESGContractIdentityModel{}, fmt.Errorf("the import ID must have the form %s", format)
		}
	}
	identity := models.ESGContractIdentityModel{
		ESGContractTargetIdentityModel: models.ESGContractTargetIdentityModel{
			SchemaID:             types.StringValue(parts[0]),
			TemplateName:         types.StringValue(parts[1]),
			ANPName:              types.StringValue(parts[2]),
			ESGName:              types.StringValue(parts[3]),
			ContractSchemaID:     types.StringValue(parts[4]),
			ContractTemplateName: types.StringValue(parts[5]),
			ContractName:         types.StringValue(parts[count-1]),
		},
	}
	if kind.HasRelationshipType() {
		identity.RelationshipType = types.StringValue(parts[6])
	}
	return identity, nil
}

func getESGContractParent(msoClient *client.Client, selector models.ESGContractModel) (ndoapi.ResolvedObject, error) {
	document, err := ndoapi.GetSchema(msoClient, selector.SchemaID.ValueString())
	if err != nil {
		return ndoapi.ResolvedObject{}, err
	}
	return document.FindRequired(selector.ParentPath())
}

func isMissingESGContractParent(err error) bool {
	var missingPath *ndoapi.SchemaPathNotFoundError
	return errors.Is(err, ndoapi.ErrNotFound) || errors.As(err, &missingPath)
}

func (r *esgContractResource) refresh(
	ctx context.Context,
	selector models.ESGContractModel,
	patchResponse *container.Container,
	afterApply bool,
	state *tfsdk.State,
	identityState *tfsdk.ResourceIdentity,
	diagnostics *diag.Diagnostics,
) {
	entry, err := selector.Entry(r.kind)
	if err != nil {
		diagnostics.AddAttributeError(path.Root("contract"), "Invalid "+r.kind.Title(), err.Error())
		return
	}
	var parent ndoapi.ResolvedObject
	var patchErr error
	if patchResponse != nil {
		document, err := ndoapi.SchemaFromResponse(selector.SchemaID.ValueString(), patchResponse)
		if err == nil {
			parent, err = document.FindRequired(selector.ParentPath())
		}
		if err == nil {
			_, found, findErr := models.FindESGContractEntry(parent.Object, r.kind, entry)
			if findErr == nil && found {
				r.setEntryState(ctx, selector, entry, state, identityState, diagnostics)
				return
			}
			err = findErr
			if err == nil {
				err = fmt.Errorf("the %s was missing from the response", r.kind.Title())
			}
		}
		patchErr = err
	}
	parent, err = getESGContractParent(r.client, selector)
	if err != nil {
		if !afterApply && isMissingESGContractParent(err) {
			state.RemoveResource(ctx)
			return
		}
		if patchErr != nil {
			diagnostics.AddError("Failed to Refresh "+r.kind.Title()+" After Apply", fmt.Sprintf("PATCH response: %s. GET fallback: %s.", patchErr, err))
			return
		}
		diagnostics.AddError(esgDiagnosticTitle(err, ""), err.Error())
		return
	}
	_, found, err := models.FindESGContractEntry(parent.Object, r.kind, entry)
	if err != nil {
		diagnostics.AddError("Failed to Read "+r.kind.Title()+" Collection", err.Error())
		return
	}
	if !found {
		if afterApply {
			diagnostics.AddError(r.kind.Title()+" Not Found After Apply", "The requested contract entry was not found on the ESG.")
			return
		}
		state.RemoveResource(ctx)
		return
	}
	r.setEntryState(ctx, selector, entry, state, identityState, diagnostics)
}

func (r *esgContractResource) setEntryState(
	ctx context.Context,
	selector models.ESGContractModel,
	entry models.ESGContractEntry,
	state *tfsdk.State,
	identity *tfsdk.ResourceIdentity,
	diagnostics *diag.Diagnostics,
) {
	data, valueDiagnostics := selector.WithEntry(entry, r.kind)
	diagnostics.Append(valueDiagnostics...)
	if diagnostics.HasError() {
		return
	}
	setESGContractState(ctx, data, data.Identity(entry), r.kind, state, identity, diagnostics)
}

func setESGContractState(
	ctx context.Context,
	data models.ESGContractModel,
	identity models.ESGContractIdentityModel,
	kind models.ESGContractKind,
	state *tfsdk.State,
	identityState *tfsdk.ResourceIdentity,
	diagnostics *diag.Diagnostics,
) {
	diagnostics.Append(state.Set(ctx, &data)...)
	if diagnostics.HasError() || identityState == nil {
		return
	}
	if kind.HasRelationshipType() {
		diagnostics.Append(identityState.Set(ctx, identity)...)
	} else {
		diagnostics.Append(identityState.Set(ctx, identity.ESGContractTargetIdentityModel)...)
	}
}
