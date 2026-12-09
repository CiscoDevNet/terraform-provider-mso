package models

import (
	"context"
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ESGModel is the aggregate ESG Terraform model.
type ESGModel struct {
	ID                      types.String `tfsdk:"id"`
	SchemaID                types.String `tfsdk:"schema_id"`
	TemplateName            types.String `tfsdk:"template_name"`
	ANPName                 types.String `tfsdk:"anp_name"`
	Name                    types.String `tfsdk:"name"`
	DisplayName             types.String `tfsdk:"display_name"`
	Description             types.String `tfsdk:"description"`
	IntraESG                types.String `tfsdk:"intra_esg"`
	Shutdown                types.Bool   `tfsdk:"shutdown"`
	PreferredGroup          types.Bool   `tfsdk:"preferred_group"`
	Annotations             types.Map    `tfsdk:"annotations"`
	Contracts               types.Set    `tfsdk:"contracts"`
	IntraESGContracts       types.Set    `tfsdk:"intra_esg_contracts"`
	EPGSelectors            types.Set    `tfsdk:"epg_selectors"`
	ExternalEPGSelectors    types.Set    `tfsdk:"external_epg_selectors"`
	SubnetSelectors         types.Map    `tfsdk:"subnet_selectors"`
	ExternalSubnetSelectors types.Map    `tfsdk:"external_subnet_selectors"`
	TagSelectors            types.Set    `tfsdk:"tag_selectors"`
	VRF                     types.Object `tfsdk:"vrf"`
	DeploymentImmediacy     types.String `tfsdk:"deployment_immediacy"`
}

// ESGIdentityModel identifies an ESG by name within a schema, template, and ANP.
type ESGIdentityModel struct {
	SchemaID     types.String `tfsdk:"schema_id"`
	TemplateName types.String `tfsdk:"template_name"`
	ANPName      types.String `tfsdk:"anp_name"`
	Name         types.String `tfsdk:"name"`
}

// ID returns the string import identifier for this ESG identity.
func (identity ESGIdentityModel) ID() string {
	return fmt.Sprintf(
		"%s/%s/%s/%s",
		identity.SchemaID.ValueString(),
		identity.TemplateName.ValueString(),
		identity.ANPName.ValueString(),
		identity.Name.ValueString(),
	)
}

// ESGPath declares the ESG location and lookup identity.
func ESGPath(templateName, anpName, esgName string) ndoapi.Path {
	return ndoapi.NewPath(
		ndoapi.PathStep{
			Field: "templates",
			Selector: &ndoapi.ObjectSelector{
				Keys: []ndoapi.ObjectIdentifier{{Field: "name", Value: templateName}},
			},
		},
		ndoapi.PathStep{
			Field: "anps",
			Selector: &ndoapi.ObjectSelector{
				Keys: []ndoapi.ObjectIdentifier{{Field: "name", Value: anpName}},
			},
		},
		ndoapi.PathStep{
			Field: "esgs",
			Selector: &ndoapi.ObjectSelector{
				Keys: []ndoapi.ObjectIdentifier{{Field: "name", Value: esgName}},
			},
		},
	)
}

func (data ESGModel) Path() ndoapi.Path {
	return ESGPath(data.TemplateName.ValueString(), data.ANPName.ValueString(), data.Name.ValueString())
}

func (data ESGModel) Identity() ESGIdentityModel {
	return ESGIdentityModel{
		SchemaID:     data.SchemaID,
		TemplateName: data.TemplateName,
		ANPName:      data.ANPName,
		Name:         data.Name,
	}
}

func ESGIdentitySchema() identityschema.Schema {
	return identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"schema_id": identityschema.StringAttribute{
				Description:       "UUID of the schema containing the ESG.",
				RequiredForImport: true,
			},
			"template_name": identityschema.StringAttribute{
				Description:       "Name of the template containing the ESG.",
				RequiredForImport: true,
			},
			"anp_name": identityschema.StringAttribute{
				Description:       "Name of the ANP containing the ESG.",
				RequiredForImport: true,
			},
			"name": identityschema.StringAttribute{
				Description:       "Name of the ESG.",
				RequiredForImport: true,
			},
		},
	}
}

func esgVRFResourceSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional: true,
		Computed: true,
		PlanModifiers: []planmodifier.Object{
			tfplugin.RequireObjectOnCreate(),
			objectplanmodifier.UseStateForUnknown(),
		},
		Attributes: vrfReferenceResourceAttributes(),
		MarkdownDescription: "VRF reference. Required when creating or replacing an ESG. " +
			"Omit on in-place updates to retain its current association.",
	}
}

func esgVRFDataSourceSchema() datasourceschema.SingleNestedAttribute {
	return datasourceschema.SingleNestedAttribute{
		Computed:            true,
		MarkdownDescription: "The VRF associated with the ESG.",
		Attributes:          vrfReferenceDataSourceAttributes(),
	}
}

func ESGResourceSchema() schema.Schema {
	return schema.Schema{
		MarkdownDescription: "Manages an ESG nested in an ANP in an MSO schema template.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				MarkdownDescription: "Stable identifier composed of the schema UUID, template name, ANP name, and ESG name.",
			},
			"schema_id": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "UUID of the schema containing the ESG.",
			},
			"template_name": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "Name of the template containing the ESG.",
			},
			"anp_name": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "Name of the ANP containing the ESG.",
			},
			"name": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "Name of the ESG.",
			},
			"display_name": schema.StringAttribute{
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				MarkdownDescription: "Display name of the ESG. Defaults to its name on create.",
			},
			"description": schema.StringAttribute{
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				MarkdownDescription: "Description of the ESG. Set to an empty string to clear it.",
			},
			"intra_esg": schema.StringAttribute{
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("enforced", "unenforced"),
				},
				MarkdownDescription: "Whether traffic within the ESG is subject to contract enforcement.",
			},
			"shutdown": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
				MarkdownDescription: "Whether the ESG is administratively shut down.",
			},
			"preferred_group": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
				MarkdownDescription: "Whether the ESG is included in the preferred group.",
			},
			"annotations":               annotationsResourceAttribute(),
			"contracts":                 esgContractCollectionResourceAttribute(ESGContractRelationship),
			"intra_esg_contracts":       esgContractCollectionResourceAttribute(ESGIntraESGContract),
			"epg_selectors":             ESGEPGSelector.inlineResourceAttribute(),
			"external_epg_selectors":    ESGExternalEPGSelector.inlineResourceAttribute(),
			"subnet_selectors":          esgSubnetSelectorsResourceAttribute(ESGSubnetSelectorInternal),
			"external_subnet_selectors": esgSubnetSelectorsResourceAttribute(ESGSubnetSelectorExternal),
			"tag_selectors":             esgTagSelectorsResourceAttribute(),
			"vrf":                       esgVRFResourceSchema(),
			"deployment_immediacy": schema.StringAttribute{
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("immediate", "lazy"),
				},
				MarkdownDescription: "Deployment immediacy of the ESG.",
			},
		},
	}
}

func ESGDataSourceSchema() datasourceschema.Schema {
	return datasourceschema.Schema{
		MarkdownDescription: "Reads an ESG nested in an ANP in an MSO schema template.",
		Attributes: map[string]datasourceschema.Attribute{
			"id": datasourceschema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Stable identifier composed of the schema UUID, template name, ANP name, and ESG name.",
			},
			"schema_id": datasourceschema.StringAttribute{
				Required:            true,
				MarkdownDescription: "UUID of the schema containing the ESG.",
			},
			"template_name": datasourceschema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Name of the template containing the ESG.",
			},
			"anp_name": datasourceschema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Name of the ANP containing the ESG.",
			},
			"name": datasourceschema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Name of the ESG.",
			},
			"display_name": datasourceschema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Display name of the ESG.",
			},
			"description": datasourceschema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Description of the ESG.",
			},
			"intra_esg": datasourceschema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Whether traffic within the ESG is subject to contract enforcement.",
			},
			"shutdown": datasourceschema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether the ESG is administratively shut down.",
			},
			"preferred_group": datasourceschema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether the ESG is included in the preferred group.",
			},
			"annotations":               annotationsDataSourceAttribute(),
			"contracts":                 esgContractCollectionDataSourceAttribute(ESGContractRelationship),
			"intra_esg_contracts":       esgContractCollectionDataSourceAttribute(ESGIntraESGContract),
			"epg_selectors":             ESGEPGSelector.inlineDataSourceAttribute(),
			"external_epg_selectors":    ESGExternalEPGSelector.inlineDataSourceAttribute(),
			"subnet_selectors":          esgSubnetSelectorsDataSourceAttribute(ESGSubnetSelectorInternal),
			"external_subnet_selectors": esgSubnetSelectorsDataSourceAttribute(ESGSubnetSelectorExternal),
			"tag_selectors":             esgTagSelectorsDataSourceAttribute(),
			"vrf":                       esgVRFDataSourceSchema(),
			"deployment_immediacy": datasourceschema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Deployment immediacy of the ESG.",
			},
		},
	}
}

// SetFromNDOObject translates an NDO ESG and retains confirmed identity if a
// later field cannot be decoded.
func (data *ESGModel) SetFromNDOObject(
	ctx context.Context,
	schemaID, templateName, anpName string,
	object map[string]any,
) error {
	name, _, err := ndoapi.StringField(object, "name", ndoapi.RequiredNonEmptyField)
	if err != nil {
		return err
	}
	data.SchemaID = types.StringValue(schemaID)
	data.TemplateName = types.StringValue(templateName)
	data.ANPName = types.StringValue(anpName)
	data.Name = types.StringValue(name)
	data.ID = types.StringValue(data.Identity().ID())

	displayName, displayNameExists, err := ndoapi.StringField(object, "displayName", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	data.DisplayName = tfplugin.StringOrNull(displayName, displayNameExists, nil)
	description, descriptionExists, err := ndoapi.StringField(object, "description", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	data.Description = tfplugin.StringOrNull(description, descriptionExists, nil)
	intraESG, intraESGExists, err := ndoapi.StringField(object, "intraEsg", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	data.IntraESG = tfplugin.StringOrNull(intraESG, intraESGExists, nil)
	shutdown, _, err := ndoapi.StringField(object, "shutdown", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	data.Shutdown = types.BoolValue(shutdown == "adminShut")
	preferredGroup, _, err := ndoapi.BoolField(object, "preferredGroup", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	data.PreferredGroup = types.BoolValue(preferredGroup)
	var annotations AnnotationsModel
	if err := annotations.SetFromNDOObject(object); err != nil {
		return fmt.Errorf("decoding ESG annotations: %w", err)
	}
	var annotationDiagnostics diag.Diagnostics
	data.Annotations = annotations.TerraformValue(ctx, &annotationDiagnostics)
	if annotationDiagnostics.HasError() {
		return fmt.Errorf("building ESG annotation state: %s", annotationDiagnostics.Errors()[0].Detail())
	}
	data.Contracts, err = readESGContractCollection(object, ESGContractRelationship)
	if err != nil {
		return err
	}
	data.IntraESGContracts, err = readESGContractCollection(object, ESGIntraESGContract)
	if err != nil {
		return err
	}
	if err := data.setEPGSelectorsFromNDO(object); err != nil {
		return fmt.Errorf("decoding ESG EPG selectors: %w", err)
	}
	data.SubnetSelectors, err = esgSubnetSelectorsTerraformValue(ESGSubnetSelectorInternal, object)
	if err != nil {
		return fmt.Errorf("decoding ESG subnet selectors: %w", err)
	}
	data.ExternalSubnetSelectors, err = esgSubnetSelectorsTerraformValue(ESGSubnetSelectorExternal, object)
	if err != nil {
		return fmt.Errorf("decoding ESG external subnet selectors: %w", err)
	}
	var tagSelectorDiagnostics diag.Diagnostics
	data.TagSelectors, err = esgTagSelectorsFromNDO(ctx, object, &tagSelectorDiagnostics)
	if err != nil {
		return fmt.Errorf("decoding ESG tag selectors: %w", err)
	}
	if tagSelectorDiagnostics.HasError() {
		return fmt.Errorf("building ESG tag selector state: %s", tagSelectorDiagnostics.Errors()[0].Detail())
	}
	deploymentImmediacy, deploymentImmediacyExists, err := ndoapi.StringField(object, "deploymentImmediacy", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	if !deploymentImmediacyExists {
		deploymentImmediacy = "lazy"
	}
	data.DeploymentImmediacy = types.StringValue(deploymentImmediacy)

	vrf, err := vrfReferenceFromNDO(object)
	if err != nil {
		return err
	}
	var vrfDiagnostics diag.Diagnostics
	data.VRF, vrfDiagnostics = vrf.terraformValue()
	if vrfDiagnostics.HasError() {
		return fmt.Errorf("building ESG VRF state: %s", vrfDiagnostics.Errors()[0].Detail())
	}
	return nil
}

// ToPayload builds an ESG from planned values. Configuration determines
// whether the resource owns optional fields such as the annotation map.
func (data ESGModel) ToPayload(ctx context.Context, configuration ESGModel, diagnostics *diag.Diagnostics) map[string]any {
	vrf := vrfReferenceFromTerraform(data.VRF, configuration.VRF, VRFReference{
		SchemaID:     data.SchemaID.ValueString(),
		TemplateName: data.TemplateName.ValueString(),
	})
	if vrf.Name == "" {
		diagnostics.AddError("Failed to Create ESG", "The `vrf` block is required when creating an ESG.")
		return nil
	}
	if vrf.SchemaID == "" || vrf.TemplateName == "" {
		diagnostics.AddAttributeError(path.Root("vrf"), "Failed to Create ESG", "The VRF schema and template must be set.")
		return nil
	}

	payload := map[string]any{
		"name":        data.Name.ValueString(),
		"displayName": data.Name.ValueString(),
		"epgType":     "security",
		"vrfRef":      vrf.ndoPath(),
	}
	data.forEachConfiguredScalar(configuration, func(attribute string, value any) {
		payload[attribute] = value
	})
	if !configuration.Annotations.IsNull() {
		annotations := AnnotationsModelFromTerraform(ctx, data.Annotations, diagnostics)
		if annotations != nil {
			payload["tagAnnotations"] = annotations.ToPayload()
		}
	}
	data.addContractCollectionToPayload(configuration.Contracts, data.Contracts, ESGContractRelationship, "contracts", payload, diagnostics)
	data.addContractCollectionToPayload(
		configuration.IntraESGContracts, data.IntraESGContracts, ESGIntraESGContract, "intra_esg_contracts", payload, diagnostics,
	)
	data.forEachConfiguredEPGSelectorCollection(configuration, diagnostics, func(kind ESGEPGSelectorKind, entries []ESGEPGSelectorEntry) error {
		items := make([]map[string]any, 0, len(entries))
		for _, entry := range entries {
			items = append(items, kind.Payload(entry))
		}
		payload[kind.Collection()] = items
		return nil
	})
	if entries := esgSubnetSelectorsFromTerraform(data.SubnetSelectors, configuration.SubnetSelectors, "subnet_selectors", diagnostics); entries != nil {
		payload[ESGSubnetSelectorInternal.Collection()] = esgSubnetSelectorsPayload(ESGSubnetSelectorInternal, entries)
	}
	if entries := esgSubnetSelectorsFromTerraform(data.ExternalSubnetSelectors, configuration.ExternalSubnetSelectors, "external_subnet_selectors", diagnostics); entries != nil {
		payload[ESGSubnetSelectorExternal.Collection()] = esgSubnetSelectorsPayload(ESGSubnetSelectorExternal, entries)
	}
	if !configuration.TagSelectors.IsNull() {
		selectors := esgTagSelectorsFromTerraform(ctx, data.TagSelectors, diagnostics)
		if diagnostics.HasError() {
			return nil
		}
		payload[ESGTagSelectorsField] = esgTagSelectorsPayload(selectors)
	}
	return payload
}

// BuildESGPatchOperations compares configured values with the latest NDO ESG.
func BuildESGPatchOperations(ctx context.Context, resolved ndoapi.ResolvedObject, plan, configuration ESGModel, diagnostics *diag.Diagnostics) *ndoapi.PatchOperations {
	operations := ndoapi.NewPatchOperations(resolved.Object, resolved.PatchPath())
	plan.forEachConfiguredScalar(configuration, operations.Set)
	if !configuration.Annotations.IsNull() {
		annotations := AnnotationsModelFromTerraform(ctx, plan.Annotations, diagnostics)
		if diagnostics.HasError() {
			return operations
		}
		if err := annotations.AddPatchOperations(operations, resolved.Object); err != nil {
			diagnostics.AddError("Failed to Update ESG Annotations", err.Error())
			return operations
		}
	}
	if !configuration.TagSelectors.IsNull() {
		selectors := esgTagSelectorsFromTerraform(ctx, plan.TagSelectors, diagnostics)
		if diagnostics.HasError() {
			return operations
		}
		if err := addESGTagSelectorOperations(operations, resolved, selectors); err != nil {
			diagnostics.AddError("Failed to Update ESG Tag Selectors", err.Error())
			return operations
		}
	}
	plan.addContractCollectionPatches(
		configuration.Contracts, plan.Contracts, ESGContractRelationship, "contracts", operations, resolved, diagnostics,
	)
	plan.addContractCollectionPatches(
		configuration.IntraESGContracts, plan.IntraESGContracts, ESGIntraESGContract, "intra_esg_contracts", operations, resolved, diagnostics,
	)
	if diagnostics.HasError() {
		return operations
	}
	plan.forEachConfiguredEPGSelectorCollection(configuration, diagnostics, func(kind ESGEPGSelectorKind, entries []ESGEPGSelectorEntry) error {
		return kind.addInlineOperations(operations, resolved, entries)
	})
	if diagnostics.HasError() {
		return operations
	}
	subnets := esgSubnetSelectorsFromTerraform(plan.SubnetSelectors, configuration.SubnetSelectors, "subnet_selectors", diagnostics)
	if err := patchESGSubnetSelectors(ESGSubnetSelectorInternal, subnets, resolved, operations); err != nil {
		diagnostics.AddError("Failed to Update ESG Subnet Selectors", err.Error())
		return operations
	}
	externalSubnets := esgSubnetSelectorsFromTerraform(
		plan.ExternalSubnetSelectors, configuration.ExternalSubnetSelectors, "external_subnet_selectors", diagnostics,
	)
	if err := patchESGSubnetSelectors(ESGSubnetSelectorExternal, externalSubnets, resolved, operations); err != nil {
		diagnostics.AddError("Failed to Update ESG External Subnet Selectors", err.Error())
		return operations
	}
	if !configuration.VRF.IsNull() {
		currentVRF, err := vrfReferenceFromNDO(resolved.Object)
		if err != nil {
			diagnostics.AddError("Failed to Read ESG VRF", err.Error())
			return operations
		}
		plannedVRF := vrfReferenceFromTerraform(plan.VRF, configuration.VRF, currentVRF)
		if plannedVRF.Name != "" && plannedVRF != currentVRF {
			if plannedVRF.SchemaID == "" || plannedVRF.TemplateName == "" {
				diagnostics.AddAttributeError(
					path.Root("vrf"),
					"Failed to Update ESG VRF",
					"Set the VRF schema and template when their values cannot be determined from the current association.",
				)
				return operations
			}
			// NDO returns a reference path, while a VRF update takes a reference object.
			operations.Set("vrfRef", plannedVRF.ndoObject())
		}
	}

	return operations
}

func (data ESGModel) forEachConfiguredScalar(configuration ESGModel, set func(string, any)) {
	if displayName := tfplugin.KnownStringPointer(data.DisplayName); !configuration.DisplayName.IsNull() && displayName != nil {
		set("displayName", *displayName)
	}
	if description := tfplugin.KnownStringPointer(data.Description); !configuration.Description.IsNull() && description != nil {
		set("description", *description)
	}
	if intraESG := tfplugin.KnownStringPointer(data.IntraESG); !configuration.IntraESG.IsNull() && intraESG != nil {
		set("intraEsg", *intraESG)
	}
	if shutdown := tfplugin.KnownBoolPointer(data.Shutdown); !configuration.Shutdown.IsNull() && shutdown != nil {
		status := "adminUp"
		if *shutdown {
			status = "adminShut"
		}
		set("shutdown", status)
	}
	if preferredGroup := tfplugin.KnownBoolPointer(data.PreferredGroup); !configuration.PreferredGroup.IsNull() && preferredGroup != nil {
		set("preferredGroup", *preferredGroup)
	}
	if deploymentImmediacy := tfplugin.KnownStringPointer(data.DeploymentImmediacy); !configuration.DeploymentImmediacy.IsNull() && deploymentImmediacy != nil {
		set("deploymentImmediacy", *deploymentImmediacy)
	}
}
