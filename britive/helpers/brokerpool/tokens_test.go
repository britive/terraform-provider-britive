package brokerpool

import (
	"fmt"
	"strings"
	"testing"
)

// britiveAccepts reports why Britive would reject step on current, or "" when it accepts it.
// These are the rules Britive enforces on a pool's tokens.
func britiveAccepts(current map[string]TokenSpec, step TokenStep) string {
	_, exists := current[step.Name]
	switch step.Op {
	case TokenOpCreate:
		if exists {
			return "token already exists"
		}
		if len(current) >= MaxTokens {
			return "pool already has 3 tokens"
		}
	case TokenOpDelete:
		if !exists {
			return "token does not exist"
		}
		if current[step.Name].Status == TokenStatusActive && countActive(current) == 1 {
			return "E1001: Cannot delete the last active token."
		}
	case TokenOpUpdate:
		if !exists {
			return "token does not exist"
		}
		if step.Status == nil && step.Description == nil {
			return "empty update"
		}
		if step.Status != nil && *step.Status == TokenStatusInactive && current[step.Name].Status == TokenStatusActive && countActive(current) == 1 {
			return "E1003: There must be at least 1 remaining active token."
		}
		if step.Status != nil && *step.Status == TokenStatusActive && current[step.Name].Status != TokenStatusActive && countActive(current) >= MaxActiveTokens {
			return "pool already has 2 active tokens"
		}
	}
	return ""
}

// allTokenSets returns every token set over names, allowed by Britive or not. Each name is
// absent, INACTIVE or ACTIVE.
func allTokenSets(names []string) []map[string]TokenSpec {
	sets := []map[string]TokenSpec{{}}
	for _, name := range names {
		var next []map[string]TokenSpec
		for _, set := range sets {
			for _, status := range []string{"", TokenStatusInactive, TokenStatusActive} {
				copySet := make(map[string]TokenSpec, len(set)+1)
				for k, v := range set {
					copySet[k] = v
				}
				if status != "" {
					copySet[name] = TokenSpec{Status: status}
				}
				next = append(next, copySet)
			}
		}
		sets = next
	}
	return sets
}

// validTokenSets returns every token set Britive allows over names: at most 3 tokens, 1 or 2
// of them ACTIVE.
func validTokenSets(names []string) []map[string]TokenSpec {
	var sets []map[string]TokenSpec
	for _, set := range allTokenSets(names) {
		if tokenSetAllowed(set) {
			sets = append(sets, set)
		}
	}
	return sets
}

func describeSet(set map[string]TokenSpec) string {
	parts := make([]string, 0, len(set))
	for _, name := range sortedNames(set) {
		parts = append(parts, fmt.Sprintf("%s=%s", name, set[name].Status))
	}
	return "{" + strings.Join(parts, " ") + "}"
}

// runTokenSteps applies NextTokenStep until the tokens match. It fails on any step Britive
// would reject, and on any step that deletes a token that is in both current and desired
// (a kept token, which the brokers may be using). It returns the steps taken.
func runTokenSteps(t *testing.T, current, desired map[string]TokenSpec) []TokenStep {
	t.Helper()
	start := current
	var steps []TokenStep
	for i := 0; i < 20; i++ {
		step, ok := NextTokenStep(current, desired)
		if !ok {
			if !TokensMatch(current, desired) {
				t.Fatalf("%s -> %s: stuck at %s after %v", describeSet(start), describeSet(desired), describeSet(current), steps)
			}
			return steps
		}
		if why := britiveAccepts(current, step); why != "" {
			t.Fatalf("%s -> %s: step %q on %s is rejected (%s) after %v", describeSet(start), describeSet(desired), step, describeSet(current), why, steps)
		}
		if step.Op == TokenOpDelete {
			if _, kept := desired[step.Name]; kept {
				t.Fatalf("%s -> %s: step %q deletes a token that is kept, after %v", describeSet(start), describeSet(desired), step, steps)
			}
		}
		steps = append(steps, step)
		current = ApplyTokenStep(current, step)
	}
	t.Fatalf("%s -> %s: no convergence after %v", describeSet(start), describeSet(desired), steps)
	return nil
}

// TestNextTokenStepAllTransitions walks every change from one allowed token set to another
// over 6 token names (171 sets, 29,241 changes), so the current and desired sets can share no
// names. Every step must be one Britive accepts, no kept token may be deleted, and every change
// must finish.
func TestNextTokenStepAllTransitions(t *testing.T) {
	sets := validTokenSets([]string{"a", "b", "c", "d", "e", "f"})
	if len(sets) != 171 {
		t.Fatalf("got %d allowed sets, want 171", len(sets))
	}
	count := 0
	for _, from := range sets {
		for _, to := range sets {
			runTokenSteps(t, from, to)
			count++
		}
	}
	if count != 29241 {
		t.Fatalf("walked %d changes, want 29241", count)
	}
}

func TestNextTokenStepNewTokenActiveBeforeOldDeleted(t *testing.T) {
	current := map[string]TokenSpec{"default": {Status: TokenStatusActive, Description: "default token for pool"}}
	desired := map[string]TokenSpec{"ci": {Status: TokenStatusActive, Description: "CI"}}
	got := runTokenSteps(t, current, desired)
	want := []string{`create ci`, `update ci status=ACTIVE`, `delete default`}
	assertSteps(t, got, want)
}

func TestNextTokenStepFullPoolExtraStep(t *testing.T) {
	current := map[string]TokenSpec{
		"a": {Status: TokenStatusActive},
		"b": {Status: TokenStatusInactive},
		"c": {Status: TokenStatusInactive},
	}
	desired := map[string]TokenSpec{
		"b": {Status: TokenStatusInactive},
		"c": {Status: TokenStatusInactive},
		"d": {Status: TokenStatusActive},
	}
	got := runTokenSteps(t, current, desired)
	want := []string{`update b status=ACTIVE`, `delete a`, `create d`, `update d status=ACTIVE`, `update b status=INACTIVE`}
	assertSteps(t, got, want)
}

func TestNextTokenStepDescriptions(t *testing.T) {
	current := map[string]TokenSpec{
		"default": {Status: TokenStatusActive, Description: "default token for pool"},
		"ci":      {Status: TokenStatusInactive, Description: "old"},
	}
	desired := map[string]TokenSpec{
		"default": {Status: TokenStatusActive, Description: ""},
		"ci":      {Status: TokenStatusActive, Description: "new"},
		"ops":     {Status: TokenStatusInactive, Description: "ops"},
	}
	got := runTokenSteps(t, current, desired)
	want := []string{`create ops`, `update ci status=ACTIVE description="new"`, `update default description=""`}
	assertSteps(t, got, want)
	if _, ok := NextTokenStep(desired, desired); ok {
		t.Fatal("expected no step when the tokens match")
	}
}

func TestValidateTokens(t *testing.T) {
	cases := []struct {
		name    string
		tokens  map[string]TokenSpec
		problem string
	}{
		{"empty", map[string]TokenSpec{}, "at least one token"},
		{"ok", map[string]TokenSpec{"a": {Status: TokenStatusActive}}, ""},
		{"ok full", map[string]TokenSpec{"a": {Status: TokenStatusActive}, "b": {Status: TokenStatusActive}, "c": {Status: TokenStatusInactive}}, ""},
		{"no active", map[string]TokenSpec{"a": {Status: TokenStatusInactive}}, "at least 1 ACTIVE token per pool; tokens has none"},
		{"too many", map[string]TokenSpec{"a": {Status: TokenStatusActive}, "b": {Status: TokenStatusInactive}, "c": {Status: TokenStatusInactive}, "d": {Status: TokenStatusInactive}}, "at most 3 tokens per pool; tokens has 4"},
		{"too many active", map[string]TokenSpec{"a": {Status: TokenStatusActive}, "b": {Status: TokenStatusActive}, "c": {Status: TokenStatusActive}}, "at most 2 ACTIVE tokens per pool; tokens has 3"},
		{"unknown status is not no active", map[string]TokenSpec{"a": {Status: TokenStatusInactive}, "b": {}}, ""},
		{"unknown status still counts as a token", map[string]TokenSpec{"a": {Status: TokenStatusActive}, "b": {}, "c": {}, "d": {}}, "at most 3 tokens"},
	}
	for _, tc := range cases {
		problems := strings.Join(ValidateTokens(tc.tokens), " ")
		if tc.problem == "" && problems != "" {
			t.Errorf("%s: unexpected problems: %s", tc.name, problems)
		}
		if tc.problem != "" && !strings.Contains(problems, tc.problem) {
			t.Errorf("%s: problems %q, want %q", tc.name, problems, tc.problem)
		}
	}
}

// TestValidateTokensMatchesBritive: over every token set of 6 names, ValidateTokens accepts a
// set exactly when Britive allows a pool to hold it. So any set that passes the plan can be
// reached with calls Britive accepts (TestNextTokenStepAllTransitions), and any other set is
// stopped in the plan, before a call changes the pool.
func TestValidateTokensMatchesBritive(t *testing.T) {
	for _, set := range allTokenSets([]string{"a", "b", "c", "d", "e", "f"}) {
		passes := len(ValidateTokens(set)) == 0
		if passes != tokenSetAllowed(set) {
			t.Fatalf("%s: ValidateTokens passes = %v, Britive allows = %v", describeSet(set), passes, tokenSetAllowed(set))
		}
	}
}

// TestNextTokenStepInvalidReachesBritiveError covers the safety net: if a set Britive does not
// allow ever got past the plan, the steps must still reach a call Britive rejects within a few
// calls, without looping or stopping silently, and every call before it must be accepted.
func TestNextTokenStepInvalidReachesBritiveError(t *testing.T) {
	names := []string{"a", "b", "c", "d", "e", "f"}
	valid := validTokenSets(names)
	var invalid []map[string]TokenSpec
	for _, set := range allTokenSets(names) {
		if len(set) >= 1 && !tokenSetAllowed(set) {
			invalid = append(invalid, set)
		}
	}
	for _, from := range valid {
		for _, to := range invalid {
			current := from
			rejected := false
			for i := 0; i < 12; i++ {
				step, ok := NextTokenStep(current, to)
				if !ok {
					t.Fatalf("%s -> %s: stopped without an error at %s", describeSet(from), describeSet(to), describeSet(current))
				}
				if britiveAccepts(current, step) != "" {
					rejected = true
					break
				}
				current = ApplyTokenStep(current, step)
			}
			if !rejected {
				t.Fatalf("%s -> %s: no call Britive rejects within 12 calls", describeSet(from), describeSet(to))
			}
		}
	}
}

func assertSteps(t *testing.T, got []TokenStep, want []string) {
	t.Helper()
	gotStrings := make([]string, len(got))
	for i, s := range got {
		gotStrings[i] = s.String()
	}
	if strings.Join(gotStrings, "; ") != strings.Join(want, "; ") {
		t.Fatalf("steps = %q, want %q", gotStrings, want)
	}
}
