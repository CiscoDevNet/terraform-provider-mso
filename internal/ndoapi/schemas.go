// Package ndoapi contains shared helpers for the Nexus Dashboard Orchestrator API.
package ndoapi

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/ciscoecosystem/mso-go-client/client"
	"github.com/ciscoecosystem/mso-go-client/container"
)

const schemasEndpoint = "api/v1/schemas"

// SchemaEndpoint returns the MSO schema endpoint for a schema UUID.
func SchemaEndpoint(schemaID string) string {
	return fmt.Sprintf("%s/%s", schemasEndpoint, url.PathEscape(schemaID))
}

// Schema is one decoded response from the schema endpoint. Schema templates
// are embedded in this response and resolved by name through Path.
type Schema struct {
	id     string
	object map[string]any
}

// SchemaFromResponse decodes a schema returned by the MSO schema endpoint.
func SchemaFromResponse(schemaID string, response *container.Container) (*Schema, error) {
	if response == nil {
		return nil, fmt.Errorf("schema %q: empty response body", schemaID)
	}
	object, ok := response.Data().(map[string]any)
	if !ok {
		return nil, fmt.Errorf("unexpected schema response type %T", response.Data())
	}
	return &Schema{id: schemaID, object: object}, nil
}

// Find resolves a model path in the fetched schema. Absence is allowed;
// malformed response fields return an error.
func (schema *Schema) Find(path Path) (ResolvedObject, bool, error) {
	resolved, found, err := path.ResolveObjectFromResponse(schema.object)
	if err != nil {
		return ResolvedObject{}, false, fmt.Errorf("schema %q: %w", schema.id, err)
	}
	return resolved, found, nil
}

// FindRequired resolves a model path. Missing paths return a typed not-found
// error; malformed response fields return a decoding error.
func (schema *Schema) FindRequired(path Path) (ResolvedObject, error) {
	resolved, missingField, found, err := path.resolveObjectFromResponse(schema.object)
	if err != nil {
		return ResolvedObject{}, fmt.Errorf("schema %q: %w", schema.id, err)
	}
	if !found {
		return ResolvedObject{}, &SchemaPathNotFoundError{SchemaID: schema.id, Field: missingField}
	}
	return resolved, nil
}

// AppendPath resolves the parent of a collection and returns its patch append
// path. Missing parents and malformed response fields return distinct errors.
func (schema *Schema) AppendPath(path Path) (string, error) {
	appendPath, missingField, found, err := path.appendPathFromResponse(schema.object)
	if err != nil {
		return "", fmt.Errorf("schema %q: %w", schema.id, err)
	}
	if !found {
		return "", &SchemaPathNotFoundError{SchemaID: schema.id, Field: missingField}
	}
	return appendPath, nil
}

// GetSchema retrieves and decodes an MSO schema by UUID.
func GetSchema(msoClient *client.Client, schemaID string) (*Schema, error) {
	endpoint := SchemaEndpoint(schemaID)
	request, err := msoClient.MakeRestRequest(http.MethodGet, endpoint, nil, true)
	if err != nil {
		return nil, fmt.Errorf("schema %q: %w", schemaID, err)
	}
	response, httpResponse, err := msoClient.Do(request)
	if err = errorForObjectNotFound(endpoint, httpResponse, err); err != nil {
		return nil, fmt.Errorf("schema %q: %w", schemaID, err)
	}
	if response != nil {
		if err := client.CheckForErrors(response, http.MethodGet); err != nil {
			return nil, fmt.Errorf("schema %q: %w", schemaID, err)
		}
	}
	return SchemaFromResponse(schemaID, response)
}
