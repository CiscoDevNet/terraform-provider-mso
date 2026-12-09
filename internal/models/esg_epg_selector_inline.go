package models

import (
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/CiscoDevNet/terraform-provider-mso/internal/tfplugin"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func (kind ESGEPGSelectorKind) inlineEntryType() types.ObjectType {
	return types.ObjectType{AttrTypes: map[string]attr.Type{
		kind.ReferenceAttribute(): types.ObjectType{AttrTypes: kind.referenceAttributeTypes()},
		"description":             types.StringType,
	}}
}

func (kind ESGEPGSelectorKind) inlineState(object map[string]any) (types.Set, error) {
	elementType := kind.inlineEntryType()
	items, _, err := ndoapi.ListField(object, kind.Collection(), ndoapi.OptionalField)
	if err != nil {
		return types.SetNull(elementType), err
	}
	elements := make([]attr.Value, 0, len(items))
	for index, item := range items {
		entryObject, ok := item.(map[string]any)
		if !ok {
			return types.SetNull(elementType), fmt.Errorf("NDO %s entry %d has unexpected type %T", kind.Collection(), index, item)
		}
		entry, err := kind.EntryFromNDO(entryObject)
		if err != nil {
			return types.SetNull(elementType), fmt.Errorf("decoding NDO %s entry %d: %w", kind.Collection(), index, err)
		}
		elements = append(elements, types.ObjectValueMust(elementType.AttrTypes, map[string]attr.Value{
			kind.ReferenceAttribute(): entry.Reference,
			"description":             entry.Description,
		}))
	}
	return types.SetValueMust(elementType, elements), nil
}

func (kind ESGEPGSelectorKind) inlineEntries(configuration, plan types.Set, parent ESGEPGSelectorParent) ([]ESGEPGSelectorEntry, error) {
	source := configuration
	if source.IsUnknown() {
		source = plan
	}
	if source.IsUnknown() {
		return nil, fmt.Errorf("%s entries must be known before applying them", kind.Title())
	}
	entries := make([]ESGEPGSelectorEntry, 0, len(source.Elements()))
	keys := make(map[string]bool, len(source.Elements()))
	for _, element := range source.Elements() {
		entry, ok := element.(types.Object)
		if !ok || entry.IsNull() || entry.IsUnknown() {
			return nil, fmt.Errorf("%s entries must be known objects", kind.Title())
		}
		rawReference, ok := entry.Attributes()[kind.ReferenceAttribute()].(types.Object)
		if !ok {
			return nil, fmt.Errorf("%s entries must have a target reference", kind.Title())
		}
		reference, diagnostics := kind.EffectiveReference(rawReference, parent)
		if diagnostics.HasError() || !kind.HasCompleteReference(reference) {
			return nil, fmt.Errorf("%s entries must have a complete target reference", kind.Title())
		}
		key := kind.ImportID(parent, reference)
		if keys[key] {
			return nil, fmt.Errorf("%s entries must have distinct target references", kind.Title())
		}
		keys[key] = true
		description := selectorReferenceString(entry.Attributes(), "description")
		if description.IsUnknown() {
			return nil, fmt.Errorf("%s description must be known before applying it", kind.Title())
		}
		entries = append(entries, ESGEPGSelectorEntry{Reference: reference, Description: description})
	}
	return entries, nil
}

func (kind ESGEPGSelectorKind) addInlineOperations(operations *ndoapi.PatchOperations, parent ndoapi.ResolvedObject, entries []ESGEPGSelectorEntry) error {
	collection := kind.Collection()
	items, exists, err := ndoapi.ListField(parent.Object, collection, ndoapi.OptionalField)
	if err != nil {
		return err
	}
	collectionPath := parent.PatchPath() + "/" + collection
	if !exists {
		if len(entries) != 0 {
			payloads := make([]map[string]any, 0, len(entries))
			for _, entry := range entries {
				payloads = append(payloads, kind.Payload(entry))
			}
			operations.Append(ndoapi.NewPatchPayload("add", collectionPath, payloads))
		}
		return nil
	}

	type existingEntry struct {
		reference types.Object
		object    map[string]any
	}
	existing := make([]existingEntry, len(items))
	for index, item := range items {
		object, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("NDO %s entry %d has unexpected type %T", collection, index, item)
		}
		reference, err := kind.referenceFromNDO(object)
		if err != nil {
			return fmt.Errorf("decoding NDO %s entry %d: %w", collection, index, err)
		}
		existing[index] = existingEntry{reference: reference, object: object}
	}

	retained := make([]bool, len(existing))
	var additions []*ndoapi.PatchPayload
	for _, entry := range entries {
		found := false
		for index, current := range existing {
			if retained[index] || !current.reference.Equal(entry.Reference) {
				continue
			}
			retained[index] = true
			found = true
			entryPath := fmt.Sprintf("%s/%d", collectionPath, index)
			child := ndoapi.NewPatchOperations(current.object, entryPath)
			child.SetString("description", tfplugin.KnownStringPointer(entry.Description), nil, true)
			operations.Append(child.Operations()...)
			break
		}
		if !found {
			additions = append(additions, ndoapi.NewPatchPayload("add", collectionPath+"/-", kind.Payload(entry)))
		}
	}
	for index := len(existing) - 1; index >= 0; index-- {
		if !retained[index] {
			operations.Append(ndoapi.NewRemovePatchPayload(fmt.Sprintf("%s/%d", collectionPath, index)))
		}
	}
	operations.Append(additions...)
	return nil
}

func (data ESGModel) epgSelectorParent() ESGEPGSelectorParent {
	return ESGEPGSelectorParent{
		SchemaID:     data.SchemaID,
		TemplateName: data.TemplateName,
		ANPName:      data.ANPName,
		ESGName:      data.Name,
	}
}

func (data *ESGModel) setEPGSelectorsFromNDO(object map[string]any) error {
	epg, err := ESGEPGSelector.inlineState(object)
	if err != nil {
		return err
	}
	external, err := ESGExternalEPGSelector.inlineState(object)
	if err != nil {
		return err
	}
	data.EPGSelectors = epg
	data.ExternalEPGSelectors = external
	return nil
}

func (data ESGModel) forEachConfiguredEPGSelectorCollection(configuration ESGModel, diagnostics *diag.Diagnostics, apply func(ESGEPGSelectorKind, []ESGEPGSelectorEntry) error) {
	collections := []struct {
		kind       ESGEPGSelectorKind
		configured types.Set
		planned    types.Set
	}{
		{ESGEPGSelector, configuration.EPGSelectors, data.EPGSelectors},
		{ESGExternalEPGSelector, configuration.ExternalEPGSelectors, data.ExternalEPGSelectors},
	}
	for _, collection := range collections {
		if collection.configured.IsNull() {
			continue
		}
		entries, err := collection.kind.inlineEntries(collection.configured, collection.planned, data.epgSelectorParent())
		if err == nil {
			err = apply(collection.kind, entries)
		}
		if err != nil {
			diagnostics.AddError("Failed to Build "+collection.kind.Title()+" Collection", err.Error())
			return
		}
	}
}
