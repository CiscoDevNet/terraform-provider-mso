package models

import (
	"fmt"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// EPGReference identifies an application EPG, including its application profile.
type EPGReference struct {
	SchemaID     string
	TemplateName string
	ANPName      string
	Name         string
}

func (reference EPGReference) ndoObject() map[string]any {
	return map[string]any{
		"schemaId":     reference.SchemaID,
		"templateName": reference.TemplateName,
		"anpName":      reference.ANPName,
		"epgName":      reference.Name,
	}
}

func epgReferenceFromNDO(value any) (EPGReference, error) {
	switch reference := value.(type) {
	case string:
		scope, name, err := selectorReferencePath(reference, "anps")
		if err != nil {
			return EPGReference{}, err
		}
		anpName, epgName, found := strings.Cut(name, "/epgs/")
		if !found || anpName == "" || epgName == "" {
			return EPGReference{}, fmt.Errorf("NDO epgRef lacks an ANP or EPG name")
		}
		return EPGReference{SchemaID: scope.schemaID, TemplateName: scope.templateName, ANPName: anpName, Name: epgName}, nil
	case map[string]any:
		scope, err := selectorReferenceScopeFromNDO(reference)
		if err != nil {
			return EPGReference{}, err
		}
		anp, _, err := ndoapi.StringField(reference, "anpName", ndoapi.RequiredNonEmptyField)
		if err != nil {
			return EPGReference{}, err
		}
		name, _, err := ndoapi.StringField(reference, "epgName", ndoapi.RequiredNonEmptyField)
		if err != nil {
			return EPGReference{}, err
		}
		return EPGReference{SchemaID: scope.schemaID, TemplateName: scope.templateName, ANPName: anp, Name: name}, nil
	default:
		return EPGReference{}, fmt.Errorf("NDO epgRef has unexpected type %T", value)
	}
}

// selectorReferenceScope contains the location shared by EPG and external EPG references.
type selectorReferenceScope struct {
	schemaID     string
	templateName string
}

func selectorReferenceScopeFromNDO(object map[string]any) (selectorReferenceScope, error) {
	schemaID, _, err := ndoapi.StringField(object, "schemaId", ndoapi.RequiredNonEmptyField)
	if err != nil {
		return selectorReferenceScope{}, err
	}
	templateName, _, err := ndoapi.StringField(object, "templateName", ndoapi.RequiredNonEmptyField)
	return selectorReferenceScope{schemaID: schemaID, templateName: templateName}, err
}

func selectorReferencePath(value, collection string) (selectorReferenceScope, string, error) {
	path, validPrefix := strings.CutPrefix(value, "/schemas/")
	schemaID, suffix, hasTemplate := strings.Cut(path, "/templates/")
	templateName, name, hasName := strings.Cut(suffix, "/"+collection+"/")
	if !validPrefix || !hasTemplate || !hasName || schemaID == "" || templateName == "" || name == "" {
		return selectorReferenceScope{}, "", fmt.Errorf("NDO %s reference has an invalid path", collection)
	}
	return selectorReferenceScope{schemaID: schemaID, templateName: templateName}, name, nil
}

func effectiveEPGSelectorLocator(configured, parent types.String) types.String {
	if configured.IsNull() {
		return parent
	}
	return configured
}
