package serverutil

import (
	"testing"

	"github.com/hashicorp/go-cty/cty"
)

func TestValidateICMPValue(t *testing.T) {
	tests := []struct {
		name    string
		input   any
		wantErr bool
	}{
		{"empty string allowed", "", false},
		{"lower boundary 0", "0", false},
		{"upper boundary 254", "254", false},
		{"above max 255", "255", true},
		{"negative", "-1", true},
		{"non-integer", "abc", true},
		{"non-string type", 5, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, errs := ValidateICMPValue(tt.input, "icmp_type")
			if gotErr := len(errs) > 0; gotErr != tt.wantErr {
				t.Errorf("ValidateICMPValue(%v) errors = %v, wantErr %v", tt.input, errs, tt.wantErr)
			}
		})
	}
}

func TestValidateServerRAM(t *testing.T) {
	tests := []struct {
		name    string
		input   int
		wantErr bool
	}{
		{"256 valid", 256, false},
		{"512 valid", 512, false},
		{"300 not divisible by 256", 300, true},
		{"0 below minimum", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diags := ValidateServerRAM(tt.input, cty.Path{})
			if diags.HasError() != tt.wantErr {
				t.Errorf("ValidateServerRAM(%d) diags = %v, wantErr %v", tt.input, diags, tt.wantErr)
			}
		})
	}
}
