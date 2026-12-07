package models

import "testing"

func TestVRFReferenceFromTerraformPreservesOmittedScope(t *testing.T) {
	const name = "new-vrf"
	current := VRFReference{Name: "old-vrf", SchemaID: "current-schema", TemplateName: "current-template"}
	tests := []struct {
		name          string
		plan          VRFReference
		configuration VRFReference
		expected      VRFReference
	}{
		{
			name:          "preserve omitted schema when template changes",
			plan:          VRFReference{Name: name, SchemaID: "prior-schema", TemplateName: "new-template"},
			configuration: VRFReference{Name: name, TemplateName: "new-template"},
			expected:      VRFReference{Name: name, SchemaID: current.SchemaID, TemplateName: "new-template"},
		},
		{
			name:          "preserve omitted template when schema changes",
			plan:          VRFReference{Name: name, SchemaID: "new-schema", TemplateName: "prior-template"},
			configuration: VRFReference{Name: name, SchemaID: "new-schema"},
			expected:      VRFReference{Name: name, SchemaID: "new-schema", TemplateName: current.TemplateName},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan, diagnostics := test.plan.terraformValue()
			if diagnostics.HasError() {
				t.Fatalf("build VRF plan: %v", diagnostics)
			}
			configuration, diagnostics := test.configuration.terraformValue()
			if diagnostics.HasError() {
				t.Fatalf("build VRF configuration: %v", diagnostics)
			}
			if got := vrfReferenceFromTerraform(plan, configuration, current); got != test.expected {
				t.Fatalf("unexpected VRF reference: got %+v, want %+v", got, test.expected)
			}
		})
	}
}
