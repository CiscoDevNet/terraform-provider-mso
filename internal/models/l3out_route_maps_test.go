package models

import (
	"reflect"
	"testing"

	"github.com/CiscoDevNet/terraform-provider-mso/internal/ndoapi"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestL3OutInboundRouteMapCreate(t *testing.T) {
	inbound := "inbound-uuid"
	enabled := true
	disabled := false
	tests := []struct {
		name        string
		importFlag  *bool
		expectError bool
	}{
		{name: "enabled", importFlag: &enabled},
		{name: "disabled", importFlag: &disabled, expectError: true},
		{name: "omitted", expectError: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var diagnostics diag.Diagnostics
			validateL3OutInboundRouteMap(nil, &inbound, test.importFlag, &diagnostics)
			if test.expectError {
				if len(diagnostics.Errors()) != 1 || diagnostics.Errors()[0].Summary() != "Invalid L3Out Inbound Route Map" {
					t.Fatalf("expected inbound route map validation to reject create, got %v", diagnostics)
				}
				return
			}
			routeMaps := L3OutRouteMapsModel{InboundUUID: types.StringValue(inbound)}
			payload := l3OutRouteMapPayload(routeMaps, L3OutBGPModel{})
			if diagnostics.HasError() || !reflect.DeepEqual(payload, map[string]any{"importRouteMapRef": inbound}) {
				t.Fatalf("expected the inbound route map at the root, got %v and %v", payload, diagnostics)
			}
		})
	}
}

func TestL3OutInboundRouteMapUpdate(t *testing.T) {
	const patchPath = "/l3outTemplate/l3outs/0"
	inbound := "inbound-uuid"
	existing := map[string]any{"importRouteControl": true}
	routeMaps := L3OutRouteMapsModel{InboundUUID: types.StringValue(inbound)}
	var diagnostics diag.Diagnostics
	validateL3OutInboundRouteMap(existing, &inbound, nil, &diagnostics)
	operations := ndoapi.NewPatchOperations(existing, patchPath)
	if err := setL3OutRouteMapOperations(operations, existing, routeMaps, L3OutBGPModel{}); err != nil {
		t.Fatal(err)
	}
	want := []*ndoapi.PatchPayload{ndoapi.NewPatchPayload("add", patchPath+"/importRouteMapRef", inbound)}
	if got := operations.Operations(); diagnostics.HasError() || !reflect.DeepEqual(got, want) {
		t.Fatalf("expected attachment to preserve enabled import route control, got %v and %v", got, diagnostics)
	}

	existing["importRouteMapRef"] = inbound
	empty := ""
	disabled := false
	validateL3OutInboundRouteMap(existing, &empty, &disabled, &diagnostics)
	routeMaps.InboundUUID = types.StringValue(empty)
	operations = ndoapi.NewPatchOperations(existing, patchPath)
	if err := setL3OutRouteMapOperations(operations, existing, routeMaps, L3OutBGPModel{}); err != nil {
		t.Fatal(err)
	}
	want = []*ndoapi.PatchPayload{ndoapi.NewRemovePatchPayload(patchPath + "/importRouteMapRef")}
	if got := operations.Operations(); diagnostics.HasError() || !reflect.DeepEqual(got, want) {
		t.Fatalf("expected disabling import route control with reference removal to be valid, got %v and %v", got, diagnostics)
	}
}
