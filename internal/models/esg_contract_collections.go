package models

import (
	"fmt"
	"strconv"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func esgContractCollectionResourceAttribute(kind ESGContractKind) schema.SetNestedAttribute {
	description := "Contract relationships managed inline on the ESG."
	if !kind.HasRelationshipType() {
		description = "Contracts managed inline for communication within the ESG."
	}
	return schema.SetNestedAttribute{
		Optional:      true,
		Computed:      true,
		PlanModifiers: []planmodifier.Set{tfplugin.UseStateForUnconfiguredSet()},
		NestedObject: schema.NestedAttributeObject{
			Attributes: esgContractResourceAttributes(kind),
		},
		MarkdownDescription: description + " Omit to observe this collection without managing it. " +
			"Configure an empty set to remove every entry in this collection.",
	}
}

func esgContractCollectionDataSourceAttribute(kind ESGContractKind) datasourceschema.SetNestedAttribute {
	description := "Contract relationships on the ESG."
	if !kind.HasRelationshipType() {
		description = "Contracts associated with communication within the ESG."
	}
	return datasourceschema.SetNestedAttribute{
		Computed: true,
		NestedObject: datasourceschema.NestedAttributeObject{
			Attributes: esgContractDataSourceAttributes(kind, false),
		},
		MarkdownDescription: description,
	}
}

func esgContractEntriesFromNDO(object map[string]any, kind ESGContractKind) ([]ESGContractEntry, bool, error) {
	rawEntries, exists, err := ndoapi.ListField(object, string(kind), ndoapi.OptionalField)
	if err != nil {
		return nil, false, err
	}
	entries := make([]ESGContractEntry, 0, len(rawEntries))
	keys := make(map[ESGContractEntry]struct{}, len(rawEntries))
	for index, raw := range rawEntries {
		object, ok := raw.(map[string]any)
		if !ok {
			return nil, false, fmt.Errorf("NDO field %s[%d] has unexpected type %T", kind, index, raw)
		}
		entry, err := esgContractEntryFromNDO(object, kind)
		if err != nil {
			return nil, false, fmt.Errorf("NDO field %s[%d]: %w", kind, index, err)
		}
		if _, duplicate := keys[entry]; duplicate {
			return nil, false, fmt.Errorf("NDO returned duplicate identities in %s", kind)
		}
		keys[entry] = struct{}{}
		entries = append(entries, entry)
	}
	return entries, exists, nil
}

func esgContractEntrySet(entries []ESGContractEntry, kind ESGContractKind) (types.Set, diag.Diagnostics) {
	objectType := types.ObjectType{AttrTypes: esgContractAttributeTypes(kind)}
	var diagnostics diag.Diagnostics
	values := make([]attr.Value, 0, len(entries))
	for _, entry := range entries {
		value, valueDiagnostics := entry.terraformValue(kind)
		diagnostics.Append(valueDiagnostics...)
		values = append(values, value)
	}
	if diagnostics.HasError() {
		return types.SetNull(objectType), diagnostics
	}
	return types.SetValue(objectType, values)
}

func esgContractEntriesFromTerraform(
	configuration, values types.Set,
	schemaID, templateName string,
	kind ESGContractKind,
) ([]ESGContractEntry, error) {
	if values.IsNull() || values.IsUnknown() {
		return nil, fmt.Errorf("the planned contract collection is not resolved")
	}

	// Once resolved, configuration distinguishes omitted scopes from stale
	// optional/computed values Terraform may have carried in prior state.
	if esgContractConfigurationKnown(configuration) {
		values = configuration
	}
	entries := make([]ESGContractEntry, 0, len(values.Elements()))
	keys := make(map[ESGContractEntry]struct{}, len(values.Elements()))
	for _, value := range values.Elements() {
		object, ok := value.(types.Object)
		if !ok {
			return nil, fmt.Errorf("the planned contract entry has unexpected type %T", value)
		}
		entry, err := esgContractEntryFromTerraform(object, schemaID, templateName, kind)
		if err != nil {
			return nil, err
		}
		if _, duplicate := keys[entry]; duplicate {
			return nil, fmt.Errorf("the same contract identity is configured more than once")
		}
		keys[entry] = struct{}{}
		entries = append(entries, entry)
	}
	return entries, nil
}

func esgContractConfigurationKnown(values types.Set) bool {
	if values.IsNull() || values.IsUnknown() {
		return false
	}
	for _, value := range values.Elements() {
		object, ok := value.(types.Object)
		if !ok || object.IsNull() || object.IsUnknown() {
			return false
		}
		for _, attribute := range object.Attributes() {
			if attribute.IsUnknown() {
				return false
			}
		}
	}
	return true
}

func readESGContractCollection(object map[string]any, kind ESGContractKind) (types.Set, error) {
	entries, _, err := esgContractEntriesFromNDO(object, kind)
	if err != nil {
		return types.SetNull(types.ObjectType{AttrTypes: esgContractAttributeTypes(kind)}), err
	}
	value, diagnostics := esgContractEntrySet(entries, kind)
	if diagnostics.HasError() {
		return value, fmt.Errorf("saving %s: %s", kind.Title(), diagnostics.Errors()[0].Detail())
	}
	return value, nil
}

func (data ESGModel) configuredContractEntries(
	configuration, plan types.Set,
	kind ESGContractKind,
	attribute string,
	diagnostics *diag.Diagnostics,
) ([]ESGContractEntry, bool) {
	if configuration.IsNull() {
		return nil, false
	}
	entries, err := esgContractEntriesFromTerraform(
		configuration, plan, data.SchemaID.ValueString(), data.TemplateName.ValueString(), kind,
	)
	if err != nil {
		diagnostics.AddAttributeError(path.Root(attribute), "Invalid ESG Contract Collection", err.Error())
		return nil, false
	}
	return entries, true
}

func (data ESGModel) addContractCollectionToPayload(
	configuration, plan types.Set,
	kind ESGContractKind,
	attribute string,
	payload map[string]any,
	diagnostics *diag.Diagnostics,
) {
	entries, owned := data.configuredContractEntries(configuration, plan, kind, attribute, diagnostics)
	if !owned {
		return
	}
	values := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		value := entry.Payload(kind)
		value["contractRef"] = entry.Reference.ndoPath()
		values = append(values, value)
	}
	payload[string(kind)] = values
}

func (data ESGModel) addContractCollectionPatches(
	configuration, plan types.Set,
	kind ESGContractKind,
	attribute string,
	operations *ndoapi.PatchOperations,
	resolved ndoapi.ResolvedObject,
	diagnostics *diag.Diagnostics,
) {
	entries, owned := data.configuredContractEntries(configuration, plan, kind, attribute, diagnostics)
	if owned {
		if err := addESGContractPatches(operations, resolved, kind, entries); err != nil {
			diagnostics.AddError("Failed to Update "+kind.Title()+" Collection", err.Error())
		}
	}
}

func addESGContractPatches(
	operations *ndoapi.PatchOperations,
	resolved ndoapi.ResolvedObject,
	kind ESGContractKind,
	desired []ESGContractEntry,
) error {
	current, exists, err := esgContractEntriesFromNDO(resolved.Object, kind)
	if err != nil {
		return err
	}
	if !exists {
		if len(desired) > 0 {
			payload := make([]map[string]any, 0, len(desired))
			for _, entry := range desired {
				payload = append(payload, entry.Payload(kind))
			}
			operations.Set(string(kind), payload)
		}
		return nil
	}
	desiredKeys := make(map[ESGContractEntry]struct{}, len(desired))
	for _, entry := range desired {
		desiredKeys[entry] = struct{}{}
	}
	collectionPath := resolved.PatchPath() + "/" + string(kind)
	// Descending indexes preserve later removal targets in this array.
	for index := len(current) - 1; index >= 0; index-- {
		if _, keep := desiredKeys[current[index]]; !keep {
			operations.Append(ndoapi.NewRemovePatchPayload(collectionPath + "/" + strconv.Itoa(index)))
		}
	}
	currentKeys := make(map[ESGContractEntry]struct{}, len(current))
	for _, entry := range current {
		currentKeys[entry] = struct{}{}
	}
	for _, entry := range desired {
		if _, exists := currentKeys[entry]; !exists {
			operations.Append(ndoapi.NewPatchPayload("add", collectionPath+"/-", entry.Payload(kind)))
		}
	}
	return nil
}
