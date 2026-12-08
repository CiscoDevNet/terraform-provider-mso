package models

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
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

const ESGTagSelectorsField = "tagSelectors"

// ESGTagSelectorEntry is shared by the inline collection and the standalone child.
type ESGTagSelectorEntry struct {
	Key         types.String `tfsdk:"key"`
	Operator    types.String `tfsdk:"operator"`
	Value       types.String `tfsdk:"value"`
	Description types.String `tfsdk:"description"`
}

// ESGTagSelectorModel locates one tag selector on an ESG.
type ESGTagSelectorModel struct {
	ID           types.String `tfsdk:"id"`
	SchemaID     types.String `tfsdk:"schema_id"`
	TemplateName types.String `tfsdk:"template_name"`
	ANPName      types.String `tfsdk:"anp_name"`
	ESGName      types.String `tfsdk:"esg_name"`
	ESGTagSelectorEntry
}

type ESGTagSelectorIdentityModel struct {
	SchemaID     types.String `tfsdk:"schema_id"`
	TemplateName types.String `tfsdk:"template_name"`
	ANPName      types.String `tfsdk:"anp_name"`
	ESGName      types.String `tfsdk:"esg_name"`
	Key          types.String `tfsdk:"key"`
	Operator     types.String `tfsdk:"operator"`
	Value        types.String `tfsdk:"value"`
}

type esgTagSelectorKey struct {
	key      string
	operator string
	value    string
}

func (entry ESGTagSelectorEntry) identityKey() esgTagSelectorKey {
	return esgTagSelectorKey{key: entry.Key.ValueString(), operator: entry.Operator.ValueString(), value: entry.Value.ValueString()}
}

func (identity ESGTagSelectorIdentityModel) ID() string {
	return strings.Join([]string{
		identity.SchemaID.ValueString(),
		identity.TemplateName.ValueString(),
		identity.ANPName.ValueString(),
		identity.ESGName.ValueString(),
		url.PathEscape(identity.Key.ValueString()),
		identity.Operator.ValueString(),
		identity.Value.ValueString(),
	}, "/")
}

func ParseESGTagSelectorID(value string) (ESGTagSelectorIdentityModel, error) {
	parts := strings.SplitN(value, "/", 7)
	if len(parts) != 7 {
		return ESGTagSelectorIdentityModel{}, invalidESGTagSelectorID()
	}
	for _, part := range parts[:6] {
		if part == "" {
			return ESGTagSelectorIdentityModel{}, invalidESGTagSelectorID()
		}
	}
	key, err := url.PathUnescape(parts[4])
	if err != nil {
		return ESGTagSelectorIdentityModel{}, fmt.Errorf("invalid escape in tag selector import key: %w", err)
	}
	switch parts[5] {
	case "equals", "contains", "regex":
	default:
		return ESGTagSelectorIdentityModel{}, fmt.Errorf("invalid tag selector operator %q in import ID", parts[5])
	}
	return ESGTagSelectorIdentityModel{
		SchemaID:     types.StringValue(parts[0]),
		TemplateName: types.StringValue(parts[1]),
		ANPName:      types.StringValue(parts[2]),
		ESGName:      types.StringValue(parts[3]),
		Key:          types.StringValue(key),
		Operator:     types.StringValue(parts[5]),
		Value:        types.StringValue(parts[6]),
	}, nil
}

func invalidESGTagSelectorID() error {
	return fmt.Errorf("the import ID must have the form <schema_id>/<template_name>/<anp_name>/<esg_name>/<key>/<operator>/<value>")
}

func (model ESGTagSelectorModel) Identity() ESGTagSelectorIdentityModel {
	return ESGTagSelectorIdentityModel{
		SchemaID: model.SchemaID, TemplateName: model.TemplateName, ANPName: model.ANPName, ESGName: model.ESGName,
		Key: model.Key, Operator: model.Operator, Value: model.Value,
	}
}

func (model ESGTagSelectorModel) ParentPath() ndoapi.Path {
	return ESGPath(model.TemplateName.ValueString(), model.ANPName.ValueString(), model.ESGName.ValueString())
}

// FindInParent resolves the current array position of this selector.
func (model ESGTagSelectorModel) FindInParent(parent ndoapi.ResolvedObject) (map[string]any, string, error) {
	items, _, err := ndoapi.ListField(parent.Object, ESGTagSelectorsField, ndoapi.OptionalField)
	if err != nil {
		return nil, "", err
	}
	var matched map[string]any
	position := ""
	for index, item := range items {
		object, entry, err := decodeESGTagSelectorItem(item, index)
		if err != nil {
			return nil, "", err
		}
		if entry.identityKey() == model.identityKey() {
			if matched != nil {
				return nil, "", fmt.Errorf("NDO %s contains duplicate selector identity", ESGTagSelectorsField)
			}
			matched = object
			position = fmt.Sprintf("%s/%s/%d", parent.PatchPath(), ESGTagSelectorsField, index)
		}
	}
	return matched, position, nil
}

func (entry *ESGTagSelectorEntry) SetFromNDOObject(object map[string]any) error {
	key, _, err := ndoapi.StringField(object, "key", ndoapi.RequiredNonEmptyField)
	if err != nil {
		return err
	}
	operator, _, err := ndoapi.StringField(object, "operator", ndoapi.RequiredNonEmptyField)
	if err != nil {
		return err
	}
	value, _, err := ndoapi.StringField(object, "value", ndoapi.RequiredField)
	if err != nil {
		return err
	}
	entry.Key = types.StringValue(key)
	entry.Operator = types.StringValue(operator)
	entry.Value = types.StringValue(value)
	description, _, err := ndoapi.StringField(object, "description", ndoapi.OptionalField)
	if err != nil {
		return err
	}
	entry.Description = types.StringValue(description)
	return nil
}

func (entry ESGTagSelectorEntry) ToPayload() map[string]any {
	payload := map[string]any{
		"key":      entry.Key.ValueString(),
		"operator": entry.Operator.ValueString(),
		"value":    entry.Value.ValueString(),
	}
	if description := tfplugin.KnownStringPointer(entry.Description); description != nil {
		payload["description"] = *description
	}
	return payload
}

func (entry ESGTagSelectorEntry) AddPatchOperations(operations *ndoapi.PatchOperations) {
	operations.SetString("description", tfplugin.KnownStringPointer(entry.Description), nil, false)
}

func ESGTagSelectorIdentitySchema() identityschema.Schema {
	attributes := make(map[string]identityschema.Attribute, 7)
	for name, description := range esgTagSelectorParentDescriptions() {
		attributes[name] = identityschema.StringAttribute{Description: description, RequiredForImport: true}
	}
	for name, description := range esgTagSelectorDescriptions() {
		attributes[name] = identityschema.StringAttribute{Description: description, RequiredForImport: true}
	}
	return identityschema.Schema{Attributes: attributes}
}

func ESGTagSelectorResourceSchema() schema.Schema {
	attributes := esgTagSelectorResourceAttributes(true)
	attributes["id"] = schema.StringAttribute{
		Computed: true,
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.UseStateForUnknown(),
		},
		MarkdownDescription: "The Terraform ID of the ESG tag selector.",
	}
	for name, description := range esgTagSelectorParentDescriptions() {
		attributes[name] = schema.StringAttribute{
			Required: true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.RequiresReplace(),
			},
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: description,
		}
	}
	return schema.Schema{
		MarkdownDescription: "Manages one tag selector on an ESG.",
		Attributes:          attributes,
	}
}

func ESGTagSelectorDataSourceSchema() datasourceschema.Schema {
	attributes := esgTagSelectorDataSourceAttributes(true)
	attributes["id"] = datasourceschema.StringAttribute{
		Computed:            true,
		MarkdownDescription: "The Terraform ID of the ESG tag selector.",
	}
	for name, description := range esgTagSelectorParentDescriptions() {
		attributes[name] = datasourceschema.StringAttribute{
			Required:            true,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			MarkdownDescription: description,
		}
	}
	return datasourceschema.Schema{
		MarkdownDescription: "Reads one tag selector on an ESG.",
		Attributes:          attributes,
	}
}

func esgTagSelectorParentDescriptions() map[string]string {
	return map[string]string{
		"schema_id":     "The ID of the schema containing the parent ESG.",
		"template_name": "The name of the schema template containing the parent ESG.",
		"anp_name":      "The name of the application network profile containing the parent ESG.",
		"esg_name":      "The name of the parent ESG.",
	}
}

func esgTagSelectorDescriptions() map[string]string {
	return map[string]string{
		"key":      "The tag key matched by the selector.",
		"operator": "The operator used to match the tag value.",
		"value":    "The tag value matched by the selector.",
	}
}

func esgTagSelectorValidators(name string) []validator.String {
	switch name {
	case "key":
		return []validator.String{stringvalidator.LengthAtLeast(1)}
	case "operator":
		return []validator.String{stringvalidator.OneOf("equals", "contains", "regex")}
	default:
		return nil
	}
}

func esgTagSelectorResourceAttributes(standalone bool) map[string]schema.Attribute {
	attributes := make(map[string]schema.Attribute, 4)
	for name, description := range esgTagSelectorDescriptions() {
		attribute := schema.StringAttribute{
			Required:            true,
			Validators:          esgTagSelectorValidators(name),
			MarkdownDescription: description,
		}
		if standalone {
			attribute.PlanModifiers = []planmodifier.String{stringplanmodifier.RequiresReplace()}
		}
		attributes[name] = attribute
	}
	description := schema.StringAttribute{
		Optional:            true,
		Computed:            true,
		MarkdownDescription: "The description of the tag selector. Set to `\"\"` to clear it.",
	}
	if standalone {
		description.PlanModifiers = []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	}
	attributes["description"] = description
	return attributes
}

func esgTagSelectorDataSourceAttributes(lookup bool) map[string]datasourceschema.Attribute {
	attributes := make(map[string]datasourceschema.Attribute, 4)
	for name, description := range esgTagSelectorDescriptions() {
		var validators []validator.String
		if lookup {
			validators = esgTagSelectorValidators(name)
		}
		attributes[name] = datasourceschema.StringAttribute{
			Required:            lookup,
			Computed:            !lookup,
			Validators:          validators,
			MarkdownDescription: description,
		}
	}
	attributes["description"] = datasourceschema.StringAttribute{
		Computed:            true,
		MarkdownDescription: "The description of the tag selector.",
	}
	return attributes
}

func esgTagSelectorsResourceAttribute() schema.SetNestedAttribute {
	return schema.SetNestedAttribute{
		Optional: true,
		Computed: true,
		PlanModifiers: []planmodifier.Set{
			tfplugin.UseStateForUnconfiguredSet(),
		},
		NestedObject: schema.NestedAttributeObject{
			Attributes: esgTagSelectorResourceAttributes(false),
		},
		MarkdownDescription: "The tag selectors on the ESG. Omit to observe the current selectors. Set to an empty set to remove all tag selectors.",
	}
}

func esgTagSelectorsDataSourceAttribute() datasourceschema.SetNestedAttribute {
	return datasourceschema.SetNestedAttribute{
		Computed: true,
		NestedObject: datasourceschema.NestedAttributeObject{
			Attributes: esgTagSelectorDataSourceAttributes(false),
		},
		MarkdownDescription: "The tag selectors on the ESG.",
	}
}

func esgTagSelectorObjectType() types.ObjectType {
	return types.ObjectType{AttrTypes: map[string]attr.Type{
		"key": types.StringType, "operator": types.StringType, "value": types.StringType, "description": types.StringType,
	}}
}

func decodeESGTagSelectorItem(item any, index int) (map[string]any, ESGTagSelectorEntry, error) {
	var entry ESGTagSelectorEntry
	object, ok := item.(map[string]any)
	if !ok {
		return nil, entry, fmt.Errorf("NDO %s[%d] has unexpected type %T", ESGTagSelectorsField, index, item)
	}
	if err := entry.SetFromNDOObject(object); err != nil {
		return nil, entry, fmt.Errorf("NDO %s[%d]: %w", ESGTagSelectorsField, index, err)
	}
	return object, entry, nil
}

func esgTagSelectorCollectionFromNDO(object map[string]any) ([]ESGTagSelectorEntry, error) {
	items, _, err := ndoapi.ListField(object, ESGTagSelectorsField, ndoapi.OptionalField)
	if err != nil {
		return nil, err
	}
	entries := make([]ESGTagSelectorEntry, 0, len(items))
	keys := make(map[esgTagSelectorKey]struct{}, len(items))
	for index, item := range items {
		_, entry, err := decodeESGTagSelectorItem(item, index)
		if err != nil {
			return nil, err
		}
		key := entry.identityKey()
		if _, exists := keys[key]; exists {
			return nil, fmt.Errorf("NDO %s contains duplicate selector identity", ESGTagSelectorsField)
		}
		keys[key] = struct{}{}
		entries = append(entries, entry)
	}
	return entries, nil
}

func esgTagSelectorsFromNDO(ctx context.Context, object map[string]any, diagnostics *diag.Diagnostics) (types.Set, error) {
	entries, err := esgTagSelectorCollectionFromNDO(object)
	if err != nil {
		return types.SetNull(esgTagSelectorObjectType()), err
	}
	result, conversionDiagnostics := types.SetValueFrom(ctx, esgTagSelectorObjectType(), entries)
	diagnostics.Append(conversionDiagnostics...)
	return result, nil
}

func esgTagSelectorsFromTerraform(ctx context.Context, value types.Set, diagnostics *diag.Diagnostics) []ESGTagSelectorEntry {
	entries := make([]ESGTagSelectorEntry, 0)
	diagnostics.Append(value.ElementsAs(ctx, &entries, false)...)
	if diagnostics.HasError() {
		return nil
	}
	keys := make(map[esgTagSelectorKey]struct{}, len(entries))
	for _, entry := range entries {
		key := entry.identityKey()
		if _, exists := keys[key]; exists {
			diagnostics.AddError("Duplicate ESG Tag Selector", "The key, operator, and value must be unique within the ESG.")
			return nil
		}
		keys[key] = struct{}{}
	}
	return entries
}

func esgTagSelectorsPayload(entries []ESGTagSelectorEntry) []map[string]any {
	payload := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		payload = append(payload, entry.ToPayload())
	}
	return payload
}

// addESGTagSelectorOperations compares by identity, keeping unchanged items in place.
func addESGTagSelectorOperations(operations *ndoapi.PatchOperations, resolved ndoapi.ResolvedObject, desired []ESGTagSelectorEntry) error {
	current, err := esgTagSelectorCollectionFromNDO(resolved.Object)
	if err != nil {
		return err
	}
	items, exists, err := ndoapi.ListField(resolved.Object, ESGTagSelectorsField, ndoapi.OptionalField)
	if err != nil {
		return err
	}
	if !exists {
		if len(desired) != 0 {
			operations.Set(ESGTagSelectorsField, esgTagSelectorsPayload(desired))
		}
		return nil
	}

	collectionPath := resolved.PatchPath() + "/" + ESGTagSelectorsField
	currentIndexes := make(map[esgTagSelectorKey]int, len(current))
	for index, entry := range current {
		currentIndexes[entry.identityKey()] = index
	}
	keep := make(map[int]struct{}, len(desired))
	var additions []*ndoapi.PatchPayload
	for _, entry := range desired {
		index, found := currentIndexes[entry.identityKey()]
		if !found {
			additions = append(additions, ndoapi.NewPatchPayload("add", collectionPath+"/-", entry.ToPayload()))
			continue
		}
		keep[index] = struct{}{}
		if entry.Description.IsNull() || entry.Description.IsUnknown() || entry.Description.Equal(current[index].Description) {
			continue
		}
		object, ok := items[index].(map[string]any)
		if !ok {
			return fmt.Errorf("NDO %s[%d] has unexpected type %T", ESGTagSelectorsField, index, items[index])
		}
		itemOperations := ndoapi.NewPatchOperations(object, fmt.Sprintf("%s/%d", collectionPath, index))
		entry.AddPatchOperations(itemOperations)
		operations.Append(itemOperations.Operations()...)
	}
	for index := len(current) - 1; index >= 0; index-- {
		if _, found := keep[index]; !found {
			operations.Append(ndoapi.NewRemovePatchPayload(fmt.Sprintf("%s/%d", collectionPath, index)))
		}
	}
	operations.Append(additions...)
	return nil
}
