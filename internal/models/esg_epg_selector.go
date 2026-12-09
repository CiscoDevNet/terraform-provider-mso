package models

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ESGEPGSelectorKind selects the ESG collection and target reference shape.
type ESGEPGSelectorKind string

const (
	ESGEPGSelector         ESGEPGSelectorKind = "epg_selector"
	ESGExternalEPGSelector ESGEPGSelectorKind = "external_epg_selector"
)

func (kind ESGEPGSelectorKind) TerraformSuffix() string {
	return "_esg_" + string(kind)
}

func (kind ESGEPGSelectorKind) Title() string {
	if kind == ESGExternalEPGSelector {
		return "ESG External EPG Selector"
	}
	return "ESG EPG Selector"
}

func (kind ESGEPGSelectorKind) Collection() string {
	if kind == ESGExternalEPGSelector {
		return "extEpgSelectors"
	}
	return "epgSelectors"
}

func (kind ESGEPGSelectorKind) ReferenceAttribute() string {
	if kind == ESGExternalEPGSelector {
		return "external_epg"
	}
	return "epg"
}

func (kind ESGEPGSelectorKind) referenceField() string {
	if kind == ESGExternalEPGSelector {
		return "extEpgRef"
	}
	return "epgRef"
}

// ESGEPGSelectorParent locates an owning ESG independently of the EPG target.
type ESGEPGSelectorParent struct {
	SchemaID     types.String `tfsdk:"schema_id"`
	TemplateName types.String `tfsdk:"template_name"`
	ANPName      types.String `tfsdk:"anp_name"`
	ESGName      types.String `tfsdk:"esg_name"`
}

func (parent ESGEPGSelectorParent) Path() ndoapi.Path {
	return ESGPath(parent.TemplateName.ValueString(), parent.ANPName.ValueString(), parent.ESGName.ValueString())
}

type ESGEPGSelectorModel struct {
	ESGEPGSelectorParent
	ID          types.String `tfsdk:"id"`
	EPG         types.Object `tfsdk:"epg"`
	Description types.String `tfsdk:"description"`
}

type ESGEPGSelectorIdentityModel struct {
	ESGEPGSelectorParent
	EPGSchemaID     types.String `tfsdk:"epg_schema_id"`
	EPGTemplateName types.String `tfsdk:"epg_template_name"`
	EPGANPName      types.String `tfsdk:"epg_anp_name"`
	EPGName         types.String `tfsdk:"epg_name"`
}

// ESGEPGSelectorEntry is the content shared by inline and standalone selectors.
type ESGEPGSelectorEntry struct {
	Reference   types.Object
	Description types.String
}

func (kind ESGEPGSelectorKind) referenceAttributeTypes() map[string]attr.Type {
	result := map[string]attr.Type{"name": types.StringType, "schema_id": types.StringType, "template_name": types.StringType}
	if kind == ESGEPGSelector {
		result["anp_name"] = types.StringType
	}
	return result
}

// EffectiveReference fills omitted scope fields from the owning ESG. Explicit
// unknown fields remain unknown until Terraform resolves their dependencies.
func (kind ESGEPGSelectorKind) EffectiveReference(reference types.Object, parent ESGEPGSelectorParent) (types.Object, diag.Diagnostics) {
	if reference.IsNull() || reference.IsUnknown() {
		return reference, nil
	}
	attributes := reference.Attributes()
	attributes["schema_id"] = effectiveEPGSelectorLocator(selectorReferenceString(attributes, "schema_id"), parent.SchemaID)
	attributes["template_name"] = effectiveEPGSelectorLocator(
		selectorReferenceString(attributes, "template_name"), parent.TemplateName,
	)
	if kind == ESGEPGSelector {
		attributes["anp_name"] = effectiveEPGSelectorLocator(selectorReferenceString(attributes, "anp_name"), parent.ANPName)
	}
	return types.ObjectValue(kind.referenceAttributeTypes(), attributes)
}

func selectorReferenceString(attributes map[string]attr.Value, field string) types.String {
	value, _ := attributes[field].(types.String)
	return value
}

func (kind ESGEPGSelectorKind) referenceFields() []string {
	if kind == ESGExternalEPGSelector {
		return []string{"schema_id", "template_name", "name"}
	}
	return []string{"schema_id", "template_name", "anp_name", "name"}
}

func (kind ESGEPGSelectorKind) referenceValues(reference types.Object) []types.String {
	fields := kind.referenceFields()
	attributes := reference.Attributes()
	values := make([]types.String, 0, len(fields))
	for _, field := range fields {
		values = append(values, selectorReferenceString(attributes, field))
	}
	return values
}

func (kind ESGEPGSelectorKind) HasCompleteReference(reference types.Object) bool {
	if reference.IsNull() || reference.IsUnknown() {
		return false
	}
	for _, value := range kind.referenceValues(reference) {
		if value.ValueString() == "" {
			return false
		}
	}
	return true
}

func (kind ESGEPGSelectorKind) referenceValue(values []string) types.Object {
	attributes := make(map[string]attr.Value, len(values))
	for index, field := range kind.referenceFields() {
		attributes[field] = types.StringValue(values[index])
	}
	return types.ObjectValueMust(kind.referenceAttributeTypes(), attributes)
}

func (kind ESGEPGSelectorKind) referenceFromNDO(object map[string]any) (types.Object, error) {
	if kind == ESGExternalEPGSelector {
		reference, err := externalEPGReferenceFromNDO(object[kind.referenceField()])
		if err != nil {
			return types.ObjectNull(kind.referenceAttributeTypes()), err
		}
		return kind.referenceValue([]string{reference.SchemaID, reference.TemplateName, reference.Name}), nil
	}
	reference, err := epgReferenceFromNDO(object[kind.referenceField()])
	if err != nil {
		return types.ObjectNull(kind.referenceAttributeTypes()), err
	}
	return kind.referenceValue([]string{reference.SchemaID, reference.TemplateName, reference.ANPName, reference.Name}), nil
}

// EntryFromNDO decodes one selector regardless of which API response supplied it.
func (kind ESGEPGSelectorKind) EntryFromNDO(object map[string]any) (ESGEPGSelectorEntry, error) {
	reference, err := kind.referenceFromNDO(object)
	if err != nil {
		return ESGEPGSelectorEntry{}, err
	}
	description, _, err := ndoapi.StringField(object, "description", ndoapi.OptionalField)
	return ESGEPGSelectorEntry{Reference: reference, Description: types.StringValue(description)}, err
}

// Payload returns the PATCH representation of an ESG selector entry.
func (kind ESGEPGSelectorKind) Payload(entry ESGEPGSelectorEntry) map[string]any {
	values := kind.referenceValues(entry.Reference)
	var reference map[string]any
	if kind == ESGExternalEPGSelector {
		reference = (ExternalEPGReference{SchemaID: values[0].ValueString(), TemplateName: values[1].ValueString(),
			Name: values[2].ValueString()}).ndoObject()
	} else {
		reference = (EPGReference{SchemaID: values[0].ValueString(), TemplateName: values[1].ValueString(),
			ANPName: values[2].ValueString(), Name: values[3].ValueString()}).ndoObject()
	}
	payload := map[string]any{kind.referenceField(): reference}
	if value := entry.Description.ValueString(); value != "" {
		payload["description"] = value
	}
	return payload
}

// Locate resolves the current collection index using the complete target reference.
func (kind ESGEPGSelectorKind) Locate(parent ndoapi.ResolvedObject, reference types.Object) (map[string]any, string, error) {
	objects, _, err := ndoapi.ListField(parent.Object, kind.Collection(), ndoapi.OptionalField)
	if err != nil {
		return nil, "", err
	}
	for index, value := range objects {
		object, ok := value.(map[string]any)
		if !ok {
			return nil, "", fmt.Errorf("NDO %s entry %d has unexpected type %T", kind.Collection(), index, value)
		}
		target, err := kind.referenceFromNDO(object)
		if err != nil {
			return nil, "", fmt.Errorf("decoding %s entry %d: %w", kind.Collection(), index, err)
		}
		if target.Equal(reference) {
			return object, fmt.Sprintf("%s/%s/%d", parent.PatchPath(), kind.Collection(), index), nil
		}
	}
	return nil, "", nil
}

func (kind ESGEPGSelectorKind) TerraformState(parent ESGEPGSelectorParent, entry ESGEPGSelectorEntry) any {
	id := types.StringValue(kind.ImportID(parent, entry.Reference))
	if kind == ESGExternalEPGSelector {
		return &ESGExternalEPGSelectorModel{
			ESGEPGSelectorParent: parent,
			ID:                   id,
			ExternalEPG:          entry.Reference,
			Description:          entry.Description,
		}
	}
	return &ESGEPGSelectorModel{
		ESGEPGSelectorParent: parent,
		ID:                   id,
		EPG:                  entry.Reference,
		Description:          entry.Description,
	}
}

func (kind ESGEPGSelectorKind) Identity(parent ESGEPGSelectorParent, reference types.Object) any {
	values := kind.referenceValues(reference)
	if kind == ESGExternalEPGSelector {
		return ESGExternalEPGSelectorIdentityModel{ESGEPGSelectorParent: parent, ExternalEPGSchemaID: values[0],
			ExternalEPGTemplateName: values[1], ExternalEPGName: values[2]}
	}
	return ESGEPGSelectorIdentityModel{ESGEPGSelectorParent: parent, EPGSchemaID: values[0],
		EPGTemplateName: values[1], EPGANPName: values[2], EPGName: values[3]}
}

func (identity ESGEPGSelectorIdentityModel) Reference() types.Object {
	return ESGEPGSelector.referenceValue([]string{identity.EPGSchemaID.ValueString(), identity.EPGTemplateName.ValueString(),
		identity.EPGANPName.ValueString(), identity.EPGName.ValueString()})
}

func (kind ESGEPGSelectorKind) ImportID(parent ESGEPGSelectorParent, reference types.Object) string {
	locators := []types.String{parent.SchemaID, parent.TemplateName, parent.ANPName, parent.ESGName}
	locators = append(locators, kind.referenceValues(reference)...)
	parts := make([]string, len(locators))
	for index, locator := range locators {
		parts[index] = url.PathEscape(locator.ValueString())
	}
	return strings.Join(parts, "/")
}

func (kind ESGEPGSelectorKind) ParseImportID(id string) (ESGEPGSelectorParent, types.Object, error) {
	parts := strings.Split(id, "/")
	emptyReference := types.ObjectNull(kind.referenceAttributeTypes())
	if len(parts) != 4+len(kind.referenceFields()) {
		return ESGEPGSelectorParent{}, emptyReference, fmt.Errorf("invalid %s import ID", kind.Title())
	}
	for index, part := range parts {
		decoded, err := url.PathUnescape(part)
		if err != nil || decoded == "" {
			return ESGEPGSelectorParent{}, emptyReference,
				fmt.Errorf("invalid %s import ID component %d", kind.Title(), index+1)
		}
		parts[index] = decoded
	}
	return ESGEPGSelectorParent{SchemaID: types.StringValue(parts[0]), TemplateName: types.StringValue(parts[1]),
		ANPName: types.StringValue(parts[2]), ESGName: types.StringValue(parts[3])}, kind.referenceValue(parts[4:]), nil
}
