package models

import (
	"fmt"
	"maps"
	"slices"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func esgSubnetSelectorsResourceAttribute(kind ESGSubnetSelectorKind) schema.MapNestedAttribute {
	return schema.MapNestedAttribute{
		Optional: true,
		Computed: true,
		PlanModifiers: []planmodifier.Map{
			mapplanmodifier.UseNonNullStateForUnknown(),
		},
		NestedObject: schema.NestedAttributeObject{
			Attributes: esgSubnetSelectorResourceFields(kind),
		},
		Validators: []validator.Map{
			mapvalidator.KeysAre(esgSubnetIPValidator{}),
			mapvalidator.NoNullValues(),
		},
		MarkdownDescription: "Subnet selectors keyed by IP address or CIDR. Omit to observe the collection. " +
			"Configure to manage all its entries, or set to an empty map to clear it.",
	}
}

func esgSubnetSelectorsDataSourceAttribute(kind ESGSubnetSelectorKind) datasourceschema.MapNestedAttribute {
	return datasourceschema.MapNestedAttribute{
		Computed: true,
		NestedObject: datasourceschema.NestedAttributeObject{
			Attributes: esgSubnetSelectorDataSourceFields(kind),
		},
		MarkdownDescription: "Subnet selectors keyed by IP address or CIDR.",
	}
}

type esgSubnetSelectorSnapshot struct {
	index  int
	object map[string]any
	entry  ESGSubnetSelectorEntry
}

func esgSubnetSelectorsFromNDO(kind ESGSubnetSelectorKind, esg map[string]any) ([]esgSubnetSelectorSnapshot, error) {
	objects, _, err := ndoapi.ListField(esg, kind.Collection(), ndoapi.OptionalField)
	if err != nil {
		return nil, err
	}
	entries := make([]esgSubnetSelectorSnapshot, 0, len(objects))
	seen := make(map[string]bool, len(objects))
	for index, value := range objects {
		object, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("NDO %s[%d] has unexpected type %T", kind.Collection(), index, value)
		}
		entry, err := esgSubnetSelectorEntryFromNDO(kind, object)
		if err != nil {
			return nil, fmt.Errorf("NDO %s[%d]: %w", kind.Collection(), index, err)
		}
		if seen[entry.IP] {
			return nil, fmt.Errorf("NDO %s contains duplicate IP %q", kind.Collection(), entry.IP)
		}
		seen[entry.IP] = true
		entries = append(entries, esgSubnetSelectorSnapshot{index: index, object: object, entry: entry})
	}
	return entries, nil
}

func esgSubnetSelectorsTerraformValue(kind ESGSubnetSelectorKind, esg map[string]any) (types.Map, error) {
	entries, err := esgSubnetSelectorsFromNDO(kind, esg)
	if err != nil {
		return types.Map{}, err
	}
	fieldTypes := map[string]attr.Type{"description": types.StringType}
	if kind == ESGSubnetSelectorExternal {
		fieldTypes["shared"] = types.BoolType
	}
	elements := make(map[string]attr.Value, len(entries))
	for _, snapshot := range entries {
		entry := snapshot.entry
		fields := map[string]attr.Value{"description": entry.Description}
		if kind == ESGSubnetSelectorExternal {
			fields["shared"] = entry.Shared
		}
		object, diagnostics := types.ObjectValue(fieldTypes, fields)
		if diagnostics.HasError() {
			return types.Map{}, fmt.Errorf("building NDO %s[%q] state: %s", kind.Collection(), entry.IP, diagnostics.Errors()[0].Detail())
		}
		elements[entry.IP] = object
	}
	result, diagnostics := types.MapValue(types.ObjectType{AttrTypes: fieldTypes}, elements)
	if diagnostics.HasError() {
		return types.Map{}, fmt.Errorf("building NDO %s state: %s", kind.Collection(), diagnostics.Errors()[0].Detail())
	}
	return result, nil
}

func esgSubnetSelectorTerraformEntry(ip string, value attr.Value) (ESGSubnetSelectorEntry, bool) {
	entry := ESGSubnetSelectorEntry{IP: ip}
	object, ok := value.(types.Object)
	if !ok || object.IsNull() || object.IsUnknown() {
		return entry, false
	}
	fields := object.Attributes()
	entry.Description, _ = fields["description"].(types.String)
	entry.Shared, _ = fields["shared"].(types.Bool)
	return entry, true
}

func esgSubnetSelectorsFromTerraform(
	plan, configuration types.Map, attribute string, diagnostics *diag.Diagnostics,
) map[string]ESGSubnetSelectorEntry {
	if configuration.IsNull() {
		return nil
	}
	if plan.IsNull() || plan.IsUnknown() {
		diagnostics.AddAttributeError(path.Root(attribute), "Unresolved ESG Subnet Selectors", "The planned selectors must be known.")
		return nil
	}
	configured := configuration.Elements()
	entries := make(map[string]ESGSubnetSelectorEntry, len(plan.Elements()))
	for ip, value := range plan.Elements() {
		entry, known := esgSubnetSelectorTerraformEntry(ip, value)
		if !known {
			diagnostics.AddAttributeError(path.Root(attribute).AtMapKey(ip), "Unresolved ESG Subnet Selector",
				"The planned selector must be known.")
			return nil
		}
		if config, known := esgSubnetSelectorTerraformEntry(ip, configured[ip]); known {
			if config.Description.IsNull() {
				entry.Description = types.StringNull()
			}
			if config.Shared.IsNull() {
				entry.Shared = types.BoolNull()
			}
		}
		entries[ip] = entry
	}
	return entries
}

func esgSubnetSelectorsPayload(kind ESGSubnetSelectorKind, entries map[string]ESGSubnetSelectorEntry) []map[string]any {
	payload := make([]map[string]any, 0, len(entries))
	for _, ip := range slices.Sorted(maps.Keys(entries)) {
		payload = append(payload, entries[ip].ToPayload(kind))
	}
	return payload
}

func patchESGSubnetSelectors(
	kind ESGSubnetSelectorKind,
	desired map[string]ESGSubnetSelectorEntry,
	resolved ndoapi.ResolvedObject,
	operations *ndoapi.PatchOperations,
) error {
	if desired == nil {
		return nil
	}
	existing, err := esgSubnetSelectorsFromNDO(kind, resolved.Object)
	if err != nil {
		return err
	}
	collectionPath := resolved.PatchPath() + "/" + kind.Collection()
	removals := make([]string, 0)
	for _, snapshot := range existing {
		entryPath := fmt.Sprintf("%s/%d", collectionPath, snapshot.index)
		if entry, found := desired[snapshot.entry.IP]; found {
			updates := ndoapi.NewPatchOperations(snapshot.object, entryPath)
			entry.AddPatchOperations(kind, entry, updates)
			operations.Append(updates.Operations()...)
			delete(desired, snapshot.entry.IP)
		} else {
			removals = append(removals, entryPath)
		}
	}
	// Complete updates before shifting indexes and remove from highest to lowest.
	for _, entryPath := range slices.Backward(removals) {
		operations.Append(ndoapi.NewRemovePatchPayload(entryPath))
	}
	return appendESGSubnetSelectors(kind, desired, resolved, operations)
}

func appendESGSubnetSelectors(
	kind ESGSubnetSelectorKind,
	added map[string]ESGSubnetSelectorEntry,
	resolved ndoapi.ResolvedObject,
	operations *ndoapi.PatchOperations,
) error {
	if len(added) == 0 {
		return nil
	}
	_, exists, err := ndoapi.ListField(resolved.Object, kind.Collection(), ndoapi.OptionalField)
	if err != nil {
		return err
	}
	if !exists {
		operations.Set(kind.Collection(), esgSubnetSelectorsPayload(kind, added))
		return nil
	}
	appendPath := resolved.PatchPath() + "/" + kind.Collection() + "/-"
	for _, entry := range esgSubnetSelectorsPayload(kind, added) {
		operations.Append(ndoapi.NewPatchPayload("add", appendPath, entry))
	}
	return nil
}
