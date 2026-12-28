package bridge

import (
	"context"
	"strings"
	"testing"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/britive/terraform-provider-britive/britive/helpers/brokerpool"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

func TestParseImportID(t *testing.T) {
	tests := []struct {
		id, suffix, want string
		wantErr          bool
	}{
		{id: "abc123", want: "abc123"},
		{id: "resource-manager/bridges/abc123", want: "abc123"},
		{id: "resource-manager/bridges/abc123/labels", suffix: "labels", want: "abc123"},
		{id: "abc123", suffix: "labels", want: "abc123"},
		{id: "resource-manager/bridges/abc123/labels", wantErr: true},
		{id: "resource-manager/bridges/abc123", suffix: "labels", wantErr: true},
		{id: "resource-manager/broker-pools/abc123", wantErr: true},
		{id: "", wantErr: true},
	}
	for _, tt := range tests {
		got, err := ParseImportID(tt.id, tt.suffix)
		if tt.wantErr {
			if err == nil {
				t.Errorf("ParseImportID(%q, %q) = %q, want an error", tt.id, tt.suffix, got)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("ParseImportID(%q, %q) = %q, %v; want %q", tt.id, tt.suffix, got, err, tt.want)
		}
	}
}

func TestParseTokenID(t *testing.T) {
	tests := []struct {
		id, bridgeID, name string
		wantErr            bool
	}{
		{id: "abc123/default", bridgeID: "abc123", name: "default"},
		{id: "resource-manager/bridges/abc123/tokens/ci-token", bridgeID: "abc123", name: "ci-token"},
		{id: "abc123", wantErr: true},
		{id: "abc123/", wantErr: true},
		{id: "resource-manager/broker-pools/abc123/tokens/ci-token", wantErr: true},
	}
	for _, tt := range tests {
		bridgeID, name, err := ParseTokenID(tt.id)
		if tt.wantErr {
			if err == nil {
				t.Errorf("ParseTokenID(%q) = %q, %q; want an error", tt.id, bridgeID, name)
			}
			continue
		}
		if err != nil || bridgeID != tt.bridgeID || name != tt.name {
			t.Errorf("ParseTokenID(%q) = %q, %q, %v; want %q, %q", tt.id, bridgeID, name, err, tt.bridgeID, tt.name)
		}
	}
	if got := TokenID("abc123", "default"); got != "abc123/default" {
		t.Errorf("TokenID = %q", got)
	}
}

func TestNamePattern(t *testing.T) {
	for _, ok := range []string{"bridge-east", "Bridge_1", "bridge east 1"} {
		if !NamePattern.MatchString(ok) {
			t.Errorf("NamePattern rejects %q", ok)
		}
	}
	for _, bad := range []string{"", "bridge.east", "bridge/east"} {
		if NamePattern.MatchString(bad) {
			t.Errorf("NamePattern accepts %q", bad)
		}
	}
}

func TestTokensToMapDropsValue(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics
	m := TokensToMap(ctx, "abc123", []britive.BridgeToken{
		{TokenName: "default", Status: "ACTIVE", TokenValue: "secret", Created: "c"},
	}, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	var tokens map[string]brokerpool.TokenModel
	diags.Append(m.ElementsAs(ctx, &tokens, false)...)
	got := tokens["default"]
	if got.ID.ValueString() != "abc123/default" || got.Status.ValueString() != "ACTIVE" || got.Description.ValueString() != "" {
		t.Errorf("default token = %+v", got)
	}
	if strings.Contains(m.String(), "secret") {
		t.Error("the token value must never be copied into the tokens map")
	}
}

func TestValidateTokensForBridge(t *testing.T) {
	problems := brokerpool.ValidateTokensFor(Kind, ShortKind, map[string]brokerpool.TokenSpec{
		"a": {Status: brokerpool.TokenStatusInactive},
	})
	if len(problems) != 1 || !strings.Contains(problems[0], "per Bridge") {
		t.Errorf("problems = %v", problems)
	}
	problems = brokerpool.ValidateTokensFor(Kind, ShortKind, map[string]brokerpool.TokenSpec{})
	if len(problems) != 1 || problems[0] != "A Bridge must have at least one token in tokens." {
		t.Errorf("problems = %v", problems)
	}
}
