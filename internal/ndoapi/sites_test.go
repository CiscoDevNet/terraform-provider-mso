package ndoapi

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/ciscoecosystem/mso-go-client/container"
)

func TestSitePolicyEndpointAndResponse(t *testing.T) {
	tests := []struct {
		policyType SitePolicyType
		endpoint   string
		collection string
		payload    string
		row        map[string]any
	}{
		{
			policyType: SitePortChannelInterface,
			endpoint:   "api/v1/pcsummary/site/site%2Fa%20%3F?uuid=policy%26uuid%2B+b",
			collection: "pcs",
			payload:    `{"spec":{"pcs":[{"pod":"1","node":101,"name":"uplink"}]}}`,
			row:        map[string]any{"pod": "1", "node": float64(101), "name": "uplink"},
		},
		{
			policyType: SiteVirtualPortChannelInterface,
			endpoint:   "api/v1/vpcsummary/site/site%2Fa%20%3F?uuid=policy%26uuid%2B+b",
			collection: "vpcs",
			payload:    `{"spec":{"vpcs":[{"pod":1,"node1":"101","node2":"102"}]}}`,
			row:        map[string]any{"pod": float64(1), "node1": "101", "node2": "102"},
		},
	}

	for _, test := range tests {
		t.Run(string(test.policyType), func(t *testing.T) {
			const uuid = "policy&uuid+ b"
			endpoint, collection, err := sitePolicyEndpoint("site/a ?", test.policyType, uuid)
			if err != nil {
				t.Fatalf("building site policy endpoint: %v", err)
			}
			if endpoint != test.endpoint || collection != test.collection {
				t.Fatalf("got endpoint %q and collection %q, want %q and %q", endpoint, collection, test.endpoint, test.collection)
			}
			response, err := container.ParseJSON([]byte(test.payload))
			if err != nil {
				t.Fatalf("parsing site policy response: %v", err)
			}
			row, err := sitePolicyFromResponse(test.policyType, uuid, collection, response, &http.Response{StatusCode: http.StatusOK})
			if err != nil {
				t.Fatalf("decoding site policy response: %v", err)
			}
			if !reflect.DeepEqual(row, test.row) {
				t.Fatalf("got policy row %#v, want %#v", row, test.row)
			}
		})
	}
}

func TestSitePolicyEndpointRejectsUnsupportedType(t *testing.T) {
	endpoint, collection, err := sitePolicyEndpoint("site-a", SitePolicyType("unsupported"), "policy-a")
	if err == nil || !strings.Contains(err.Error(), `unsupported site policy type "unsupported"`) {
		t.Fatalf("expected unsupported policy type error, got %v", err)
	}
	if endpoint != "" || collection != "" {
		t.Fatalf("expected no endpoint or collection, got %q and %q", endpoint, collection)
	}
}

func TestSitePolicyFromResponseRejectsInvalidResponses(t *testing.T) {
	tests := []struct {
		name       string
		payload    string
		httpStatus int
		expected   string
	}{
		{name: "nil response", expected: "empty pc summary response"},
		{name: "null response", payload: `null`, expected: "invalid pc summary response type <nil>"},
		{name: "array response", payload: `[]`, expected: "invalid pc summary response type []interface {}"},
		{name: "missing spec", payload: `{}`, expected: `NDO field "spec" is required`},
		{name: "invalid spec", payload: `{"spec":[]}`, expected: `NDO field "spec" has unexpected type []interface {}`},
		{name: "missing collection", payload: `{"spec":{}}`, expected: `expected one pc for UUID "policy-a", got 0`},
		{name: "invalid collection", payload: `{"spec":{"pcs":{}}}`, expected: `NDO field "pcs" has unexpected type map[string]interface {}`},
		{name: "empty collection", payload: `{"spec":{"pcs":[]}}`, expected: `expected one pc for UUID "policy-a", got 0`},
		{name: "multiple rows", payload: `{"spec":{"pcs":[{},{}]}}`, expected: `expected one pc for UUID "policy-a", got 2`},
		{name: "invalid row", payload: `{"spec":{"pcs":["wrong"]}}`, expected: "invalid pc summary entry type string"},
		{name: "NDO error", payload: `{"error":"unavailable","error_code":"failure"}`, expected: "unavailable"},
		{
			name:       "non-OK status",
			payload:    `{"spec":{"pcs":[{}]}}`,
			httpStatus: http.StatusCreated,
			expected:   "pc summary returned HTTP status 201",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var response *container.Container
			if test.payload != "" {
				var err error
				response, err = container.ParseJSON([]byte(test.payload))
				if err != nil {
					t.Fatalf("parsing site policy response: %v", err)
				}
			}
			status := http.StatusOK
			if test.httpStatus != 0 {
				status = test.httpStatus
			}
			row, err := sitePolicyFromResponse(SitePortChannelInterface, "policy-a", "pcs", response, &http.Response{StatusCode: status})
			if err == nil || !strings.Contains(err.Error(), test.expected) {
				t.Fatalf("expected error containing %q, got %v", test.expected, err)
			}
			if row != nil {
				t.Fatalf("expected no policy row for an invalid response, got %v", row)
			}
		})
	}
}
