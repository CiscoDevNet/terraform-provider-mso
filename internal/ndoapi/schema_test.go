package ndoapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/ciscoecosystem/mso-go-client/container"
)

func TestSchemaEndpoint(t *testing.T) {
	for _, test := range []struct{ id, want string }{
		{"schema-123", "api/v1/schemas/schema-123"},
		{"schema/123", "api/v1/schemas/schema%2F123"},
	} {
		if got := SchemaEndpoint(test.id); got != test.want {
			t.Errorf("SchemaEndpoint(%q) = %q, want %q", test.id, got, test.want)
		}
	}
}

func TestSchemaFromResponseResolvesNestedTemplatePath(t *testing.T) {
	response, err := container.ParseJSON([]byte(`{"templates":[{"name":"Tenant Template","anps":[{"name":"App","esgs":[{"name":"Security","epgType":"security"}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	schema, err := SchemaFromResponse("schema-123", response)
	if err != nil {
		t.Fatal(err)
	}
	path := NewPath(
		PathStep{Field: "templates", Selector: &ObjectSelector{Keys: []ObjectIdentifier{{Field: "name", Value: "Tenant Template"}}}},
		PathStep{Field: "anps", Selector: &ObjectSelector{Keys: []ObjectIdentifier{{Field: "name", Value: "App"}}}},
		PathStep{Field: "esgs", Selector: &ObjectSelector{Keys: []ObjectIdentifier{{Field: "name", Value: "Security"}}}},
	)
	resolved, err := schema.FindRequired(path)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Object["epgType"] != "security" {
		t.Fatalf("unexpected ESG object: %#v", resolved.Object)
	}
	if resolved.PatchPath() != "/templates/0/anps/0/esgs/0" {
		t.Fatalf("unexpected patch path %q", resolved.PatchPath())
	}
}

func TestSchemaAppendPathResolvesNestedTemplateAndANP(t *testing.T) {
	response, err := container.ParseJSON([]byte(`{"templates":[{"name":"Tenant Template","anps":[{"name":"App","esgs":[]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	schema, err := SchemaFromResponse("schema-123", response)
	if err != nil {
		t.Fatal(err)
	}
	path := NewPath(
		PathStep{Field: "templates", Selector: &ObjectSelector{Keys: []ObjectIdentifier{{Field: "name", Value: "Tenant Template"}}}},
		PathStep{Field: "anps", Selector: &ObjectSelector{Keys: []ObjectIdentifier{{Field: "name", Value: "App"}}}},
		PathStep{Field: "esgs", Selector: &ObjectSelector{Keys: []ObjectIdentifier{{Field: "name", Value: "new"}}}},
	)
	got, err := schema.AppendPath(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != "/templates/0/anps/0/esgs/-" {
		t.Fatalf("unexpected append path %q", got)
	}
}

func TestSchemaFindRequiredReturnsTypedMissingPath(t *testing.T) {
	response, err := container.ParseJSON([]byte(`{"templates":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	schema, err := SchemaFromResponse("schema-123", response)
	if err != nil {
		t.Fatal(err)
	}
	_, err = schema.FindRequired(NewPath(PathStep{Field: "templates", Selector: &ObjectSelector{Keys: []ObjectIdentifier{{Field: "name", Value: "missing"}}}}))
	var pathError *SchemaPathNotFoundError
	if !errors.As(err, &pathError) || !errors.Is(err, ErrSchemaPathNotFound) {
		t.Fatalf("expected typed schema path error, got %v", err)
	}
	if !strings.Contains(err.Error(), `schema "schema-123"`) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSchemaFromResponseRejectsMalformedResponses(t *testing.T) {
	response, err := container.ParseJSON([]byte(`[]`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SchemaFromResponse("schema-123", response); err == nil || !strings.Contains(err.Error(), "unexpected schema response type") {
		t.Fatalf("expected malformed response error, got %v", err)
	}
	if _, err := SchemaFromResponse("schema-123", nil); err == nil || !strings.Contains(err.Error(), `schema "schema-123": empty response body`) {
		t.Fatalf("expected empty response error, got %v", err)
	}
}
