package models

import (
	"fmt"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ESGContractKind identifies the target collection and its entry shape.
type ESGContractKind string

const ESGContractRelationship ESGContractKind = "contractRelationships"

func (kind ESGContractKind) HasRelationshipType() bool {
	return kind == ESGContractRelationship
}

func (kind ESGContractKind) Title() string {
	if kind.HasRelationshipType() {
		return "ESG Contract"
	}
	return "Intra-ESG Contract"
}

// ESGContractModel locates one contract entry on an ESG.
type ESGContractModel struct {
	ID           types.String `tfsdk:"id"`
	SchemaID     types.String `tfsdk:"schema_id"`
	TemplateName types.String `tfsdk:"template_name"`
	ANPName      types.String `tfsdk:"anp_name"`
	ESGName      types.String `tfsdk:"esg_name"`
	Contract     types.Object `tfsdk:"contract"`
}

// ESGContractTargetIdentityModel describes the common structured import identity.
type ESGContractTargetIdentityModel struct {
	SchemaID             types.String `tfsdk:"schema_id"`
	TemplateName         types.String `tfsdk:"template_name"`
	ANPName              types.String `tfsdk:"anp_name"`
	ESGName              types.String `tfsdk:"esg_name"`
	ContractSchemaID     types.String `tfsdk:"contract_schema_id"`
	ContractTemplateName types.String `tfsdk:"contract_template_name"`
	ContractName         types.String `tfsdk:"contract_name"`
}

// ESGContractIdentityModel identifies a provider or consumer relationship.
type ESGContractIdentityModel struct {
	ESGContractTargetIdentityModel
	RelationshipType types.String `tfsdk:"relationship_type"`
}

func (data ESGContractModel) ParentPath() ndoapi.Path {
	return ESGPath(data.TemplateName.ValueString(), data.ANPName.ValueString(), data.ESGName.ValueString())
}

func (data ESGContractModel) WithEntry(entry ESGContractEntry, kind ESGContractKind) (ESGContractModel, diag.Diagnostics) {
	value, diagnostics := entry.terraformValue(kind)
	data.Contract = value
	data.ID = types.StringValue(data.Identity(entry).ID(kind))
	return data, diagnostics
}

func (data ESGContractModel) Identity(entry ESGContractEntry) ESGContractIdentityModel {
	return ESGContractIdentityModel{
		ESGContractTargetIdentityModel: ESGContractTargetIdentityModel{
			SchemaID:             data.SchemaID,
			TemplateName:         data.TemplateName,
			ANPName:              data.ANPName,
			ESGName:              data.ESGName,
			ContractSchemaID:     types.StringValue(entry.Reference.SchemaID),
			ContractTemplateName: types.StringValue(entry.Reference.TemplateName),
			ContractName:         types.StringValue(entry.Reference.Name),
		},
		RelationshipType: types.StringValue(entry.RelationshipType),
	}
}

func (identity ESGContractIdentityModel) ID(kind ESGContractKind) string {
	parts := []string{
		identity.SchemaID.ValueString(), identity.TemplateName.ValueString(),
		identity.ANPName.ValueString(), identity.ESGName.ValueString(),
		identity.ContractSchemaID.ValueString(), identity.ContractTemplateName.ValueString(),
	}
	if kind.HasRelationshipType() {
		parts = append(parts, identity.RelationshipType.ValueString())
	}
	return strings.Join(append(parts, identity.ContractName.ValueString()), "/")
}

func (identity ESGContractIdentityModel) Model(kind ESGContractKind) (ESGContractModel, diag.Diagnostics) {
	data := ESGContractModel{
		SchemaID: identity.SchemaID, TemplateName: identity.TemplateName,
		ANPName: identity.ANPName, ESGName: identity.ESGName,
	}
	entry := ESGContractEntry{
		Reference: ContractReference{
			SchemaID:     identity.ContractSchemaID.ValueString(),
			TemplateName: identity.ContractTemplateName.ValueString(),
			Name:         identity.ContractName.ValueString(),
		},
		RelationshipType: identity.RelationshipType.ValueString(),
	}
	return data.WithEntry(entry, kind)
}

func (data ESGContractModel) Entry(kind ESGContractKind) (ESGContractEntry, error) {
	return esgContractEntryFromTerraform(data.Contract, data.SchemaID.ValueString(), data.TemplateName.ValueString(), kind)
}

// ContractWithPlannedScope resolves defaults from configuration and parent plan.
// An explicitly unknown scope remains unknown until Terraform resolves it.
func (data ESGContractModel) ContractWithPlannedScope(configuration types.Object, kind ESGContractKind) (types.Object, diag.Diagnostics) {
	if data.Contract.IsNull() || data.Contract.IsUnknown() || configuration.IsNull() || configuration.IsUnknown() {
		return data.Contract, nil
	}
	attributes := data.Contract.Attributes()
	configured := configuration.Attributes()
	if configured["schema_id"].IsNull() {
		attributes["schema_id"] = data.SchemaID
	}
	if configured["template_name"].IsNull() {
		attributes["template_name"] = data.TemplateName
	}
	return types.ObjectValue(esgContractAttributeTypes(kind), attributes)
}

func ESGContractIdentitySchema(kind ESGContractKind) identityschema.Schema {
	attributes := map[string]identityschema.Attribute{}
	for name, description := range esgContractLocatorDescriptions() {
		attributes[name] = identityschema.StringAttribute{Description: description, RequiredForImport: true}
	}
	attributes["contract_schema_id"] = identityschema.StringAttribute{
		Description: "The ID of the schema containing the contract.", RequiredForImport: true,
	}
	attributes["contract_template_name"] = identityschema.StringAttribute{
		Description: "The name of the template containing the contract.", RequiredForImport: true,
	}
	attributes["contract_name"] = identityschema.StringAttribute{
		Description: "The name of the referenced contract.", RequiredForImport: true,
	}
	if kind.HasRelationshipType() {
		attributes["relationship_type"] = identityschema.StringAttribute{
			Description: "The relationship of the ESG to the contract.", RequiredForImport: true,
		}
	}
	return identityschema.Schema{Attributes: attributes}
}

func ESGContractResourceSchema(kind ESGContractKind) schema.Schema {
	attributes := make(map[string]schema.Attribute)
	for name, description := range esgContractLocatorDescriptions() {
		attributes[name] = schema.StringAttribute{
			Required:            true,
			MarkdownDescription: description,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		}
	}
	attributes["id"] = schema.StringAttribute{
		Computed:            true,
		MarkdownDescription: "The stable identifier of the ESG contract entry.",
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
	}
	attributes["contract"] = schema.SingleNestedAttribute{
		Required:            true,
		Attributes:          esgContractResourceAttributes(kind),
		MarkdownDescription: "The contract associated with the ESG.",
	}
	return schema.Schema{
		MarkdownDescription: "Manages one " + kind.Title() + " association.",
		Attributes:          attributes,
	}
}

func ESGContractDataSourceSchema(kind ESGContractKind) datasourceschema.Schema {
	attributes := make(map[string]datasourceschema.Attribute)
	for name, description := range esgContractLocatorDescriptions() {
		attributes[name] = datasourceschema.StringAttribute{
			Required:            true,
			MarkdownDescription: description,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
		}
	}
	attributes["id"] = datasourceschema.StringAttribute{
		Computed:            true,
		MarkdownDescription: "The stable identifier of the ESG contract entry.",
	}
	attributes["contract"] = datasourceschema.SingleNestedAttribute{
		Required:            true,
		Attributes:          esgContractDataSourceAttributes(kind, true),
		MarkdownDescription: "The contract associated with the ESG.",
	}
	return datasourceschema.Schema{
		MarkdownDescription: "Reads one " + kind.Title() + " association.",
		Attributes:          attributes,
	}
}

func esgContractLocatorDescriptions() map[string]string {
	return map[string]string{
		"schema_id":     "The ID of the schema containing the ESG.",
		"template_name": "The name of the template containing the ESG.",
		"anp_name":      "The name of the application network profile containing the ESG.",
		"esg_name":      "The name of the ESG.",
	}
}

func esgContractResourceAttributes(kind ESGContractKind) map[string]schema.Attribute {
	attributes := contractReferenceResourceAttributes()
	if kind.HasRelationshipType() {
		attributes["type"] = schema.StringAttribute{
			Required:            true,
			Validators:          []validator.String{stringvalidator.OneOf("consumer", "provider")},
			MarkdownDescription: "The relationship of the ESG to the contract.",
		}
	}
	return attributes
}

func esgContractDataSourceAttributes(kind ESGContractKind, lookup bool) map[string]datasourceschema.Attribute {
	attributes := contractReferenceDataSourceAttributes(lookup)
	if kind.HasRelationshipType() {
		attributes["type"] = datasourceschema.StringAttribute{
			Required:            lookup,
			Computed:            !lookup,
			Validators:          []validator.String{stringvalidator.OneOf("consumer", "provider")},
			MarkdownDescription: "The relationship of the ESG to the contract.",
		}
	}
	return attributes
}

func esgContractAttributeTypes(kind ESGContractKind) map[string]attr.Type {
	attributes := contractReferenceAttributeTypes()
	if kind.HasRelationshipType() {
		attributes["type"] = types.StringType
	}
	return attributes
}

// ESGContractEntry is a normalized entry shared by a standalone child and the
// inline ESG collection. Its full identity is safe to use as a map key.
type ESGContractEntry struct {
	Reference        ContractReference
	RelationshipType string
}

func (entry ESGContractEntry) terraformValue(kind ESGContractKind) (types.Object, diag.Diagnostics) {
	attributes := entry.Reference.terraformAttributes()
	if kind.HasRelationshipType() {
		attributes["type"] = types.StringValue(entry.RelationshipType)
	}
	return types.ObjectValue(esgContractAttributeTypes(kind), attributes)
}

func (entry ESGContractEntry) Payload(kind ESGContractKind) map[string]any {
	payload := map[string]any{"contractRef": entry.Reference.ndoObject()}
	if kind.HasRelationshipType() {
		payload["relationshipType"] = entry.RelationshipType
	}
	return payload
}

func esgContractEntryFromTerraform(value types.Object, schemaID, templateName string, kind ESGContractKind) (ESGContractEntry, error) {
	if value.IsNull() || value.IsUnknown() {
		return ESGContractEntry{}, fmt.Errorf("the contract reference was not resolved")
	}
	attributes := value.Attributes()
	name, _ := attributes["name"].(types.String)
	referenceSchema, _ := attributes["schema_id"].(types.String)
	referenceTemplate, _ := attributes["template_name"].(types.String)
	if referenceSchema.ValueString() != "" {
		schemaID = referenceSchema.ValueString()
	}
	if referenceTemplate.ValueString() != "" {
		templateName = referenceTemplate.ValueString()
	}
	if name.ValueString() == "" || schemaID == "" || templateName == "" {
		return ESGContractEntry{}, fmt.Errorf("the contract must have a name, schema ID, and template name")
	}
	entry := ESGContractEntry{
		Reference: ContractReference{SchemaID: schemaID, TemplateName: templateName, Name: name.ValueString()},
	}
	if kind.HasRelationshipType() {
		role, _ := attributes["type"].(types.String)
		entry.RelationshipType = role.ValueString()
		if entry.RelationshipType != "consumer" && entry.RelationshipType != "provider" {
			return ESGContractEntry{}, fmt.Errorf("the contract type must be consumer or provider")
		}
	}
	return entry, nil
}

func esgContractEntryFromNDO(object map[string]any, kind ESGContractKind) (ESGContractEntry, error) {
	reference, err := contractReferenceFromNDO(object["contractRef"])
	if err != nil {
		return ESGContractEntry{}, err
	}
	entry := ESGContractEntry{Reference: reference}
	if kind.HasRelationshipType() {
		entry.RelationshipType, _, err = ndoapi.StringField(object, "relationshipType", ndoapi.RequiredNonEmptyField)
	}
	return entry, err
}

// FindESGContractEntry resolves a contract by its complete normalized identity.
// Keep the original index for subsequent JSON PATCH operations.
func FindESGContractEntry(object map[string]any, kind ESGContractKind, desired ESGContractEntry) (int, bool, error) {
	entries, _, err := esgContractEntriesFromNDO(object, kind)
	if err != nil {
		return 0, false, err
	}
	for index, entry := range entries {
		if entry == desired {
			return index, true, nil
		}
	}
	return 0, false, nil
}
