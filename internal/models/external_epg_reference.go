package models

import (
	"fmt"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
)

// ExternalEPGReference identifies a template-scoped external EPG.
type ExternalEPGReference struct {
	SchemaID     string
	TemplateName string
	Name         string
}

func (reference ExternalEPGReference) ndoObject() map[string]any {
	return map[string]any{
		"schemaId":        reference.SchemaID,
		"templateName":    reference.TemplateName,
		"externalEpgName": reference.Name,
	}
}

func externalEPGReferenceFromNDO(value any) (ExternalEPGReference, error) {
	switch reference := value.(type) {
	case string:
		scope, name, err := selectorReferencePath(reference, "externalEpgs")
		return ExternalEPGReference{SchemaID: scope.schemaID, TemplateName: scope.templateName, Name: name}, err
	case map[string]any:
		scope, err := selectorReferenceScopeFromNDO(reference)
		if err != nil {
			return ExternalEPGReference{}, err
		}
		name, _, err := ndoapi.StringField(reference, "externalEpgName", ndoapi.RequiredNonEmptyField)
		return ExternalEPGReference{SchemaID: scope.schemaID, TemplateName: scope.templateName, Name: name}, err
	default:
		return ExternalEPGReference{}, fmt.Errorf("NDO extEpgRef has unexpected type %T", value)
	}
}
