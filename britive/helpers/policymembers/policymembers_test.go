package policymembers

import (
	"errors"
	"strings"
	"testing"

	"github.com/britive/terraform-provider-britive/britive-client-go"
)

type fakeResolver struct {
	ids   map[string]string // "type/name" -> id
	calls int
}

func (f *fakeResolver) ResolvePolicyMemberID(memberType, name string) (string, error) {
	f.calls++
	if id, ok := f.ids[memberType+"/"+name]; ok {
		return id, nil
	}
	return "", errors.New("no " + memberType + " named " + name)
}

func TestParse(t *testing.T) {
	members, err := Parse(`{"users":[{"name":"alice"},{"id":"u2"}],"tags":[{"name":"ops"}]}`)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if Count(members) != 3 {
		t.Fatalf("want 3 members, got %d", Count(members))
	}
	if members["users"][0].Name != "alice" || members["users"][1].ID != "u2" {
		t.Fatalf("unexpected users: %+v", members["users"])
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"not json":          `nope`,
		"unknown type":      `{"groups":[{"name":"a"}]}`,
		"tokens not config": `{"tokens":[{"id":"t1"}]}`,
		"both id and name":  `{"users":[{"id":"u1","name":"alice"}]}`,
		"neither":           `{"users":[{}]}`,
		"unknown field":     `{"users":[{"email":"a@b.c"}]}`,
		"duplicate name":    `{"users":[{"name":"alice"},{"name":"alice"}]}`,
		"duplicate id":      `{"tags":[{"id":"t1"},{"id":"t1"}]}`,
	}
	for name, raw := range cases {
		if _, err := Parse(raw); err == nil {
			t.Errorf("%s: want error for %s", name, raw)
		}
	}
}

func TestParseEmptyCountsZero(t *testing.T) {
	members, err := Parse(`{"users":[]}`)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if Count(members) != 0 {
		t.Fatalf("want 0 members, got %d", Count(members))
	}
}

func TestResolve(t *testing.T) {
	r := &fakeResolver{ids: map[string]string{"users/alice": "u1", "aiIdentities/bot": "a1"}}
	members, _ := Parse(`{"users":[{"name":"alice"},{"id":"u2"}],"aiIdentities":[{"name":"bot"}]}`)

	resolved, err := Resolve(r, members)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if resolved["users"][0].ID != "u1" || resolved["users"][1].ID != "u2" || resolved["aiIdentities"][0].ID != "a1" {
		t.Fatalf("unexpected result: %+v", resolved)
	}
	if r.calls != 2 {
		t.Fatalf("want 2 lookups, got %d", r.calls)
	}
}

func TestResolveReportsEveryFailure(t *testing.T) {
	r := &fakeResolver{ids: map[string]string{}}
	members, _ := Parse(`{"users":[{"name":"alice"}],"tags":[{"name":"ops"}]}`)

	_, err := Resolve(r, members)
	if err == nil || !strings.Contains(err.Error(), "alice") || !strings.Contains(err.Error(), "ops") {
		t.Fatalf("want both failures reported, got %v", err)
	}
}

func TestMatch(t *testing.T) {
	actual := britive.PolicyMembers{
		"users": {{ID: "u1", Name: "alice"}, {ID: "u2", Name: "bob"}},
		"tags":  {{ID: "t1", Name: "ops"}},
	}
	r := &fakeResolver{}

	cases := map[string]struct {
		config string
		want   bool
	}{
		"by name":         {`{"users":[{"name":"bob"},{"name":"alice"}],"tags":[{"name":"ops"}]}`, true},
		"by id":           {`{"users":[{"id":"u1"},{"id":"u2"}],"tags":[{"id":"t1"}]}`, true},
		"mixed":           {`{"users":[{"name":"alice"},{"id":"u2"}],"tags":[{"id":"t1"}]}`, true},
		"empty type kept": {`{"users":[{"name":"alice"},{"name":"bob"}],"tags":[{"name":"ops"}],"aiIdentities":[]}`, true},
		"missing member":  {`{"users":[{"name":"alice"}],"tags":[{"name":"ops"}]}`, false},
		"extra member":    {`{"users":[{"name":"alice"},{"name":"bob"},{"name":"carol"}],"tags":[{"name":"ops"}]}`, false},
		"wrong name":      {`{"users":[{"name":"alice"},{"name":"carol"}],"tags":[{"name":"ops"}]}`, false},
		"missing type":    {`{"users":[{"name":"alice"},{"name":"bob"}]}`, false},
	}
	for name, tc := range cases {
		configured, err := Parse(tc.config)
		if err != nil {
			t.Fatalf("%s: parse: %s", name, err)
		}
		got, err := Match(r, configured, actual)
		if err != nil {
			t.Fatalf("%s: unexpected error: %s", name, err)
		}
		if got != tc.want {
			t.Errorf("%s: want %v, got %v", name, tc.want, got)
		}
	}
}

func TestMatchNoLookupWhenNamesMatch(t *testing.T) {
	actual := britive.PolicyMembers{"users": {{ID: "u1", Name: "alice"}}}
	r := &fakeResolver{}
	configured, _ := Parse(`{"users":[{"name":"alice"}]}`)
	if got, err := Match(r, configured, actual); err != nil || !got || r.calls != 0 {
		t.Fatalf("want match with no lookups, got %v, %v, %d lookups", got, err, r.calls)
	}
}

// A name written with other capitals than Britive returns is looked up, so it does not show as
// a change on every plan.
func TestMatchNameWithDifferentCase(t *testing.T) {
	actual := britive.PolicyMembers{"users": {{ID: "u1", Name: "alice"}}}
	r := &fakeResolver{ids: map[string]string{"users/Alice": "u1"}}
	configured, _ := Parse(`{"users":[{"name":"Alice"}]}`)
	if got, err := Match(r, configured, actual); err != nil || !got {
		t.Fatalf("want match, got %v, %v", got, err)
	}
}

// A configured name that no longer exists is a change, not an error, so refresh still works.
func TestMatchDeletedNameIsChange(t *testing.T) {
	actual := britive.PolicyMembers{"users": {{ID: "u1", Name: "alice"}}}
	configured, _ := Parse(`{"users":[{"name":"gone"}]}`)
	if got, err := Match(&fakeResolver{}, configured, actual); err != nil || got {
		t.Fatalf("want no match and no error, got %v, %v", got, err)
	}
}

// The same member by name and by ID is caught after the lookup.
func TestResolveSameMemberByNameAndID(t *testing.T) {
	r := &fakeResolver{ids: map[string]string{"users/alice": "u1"}}
	members, _ := Parse(`{"users":[{"name":"alice"},{"id":"u1"}]}`)
	_, err := Resolve(r, members)
	if err == nil || !strings.Contains(err.Error(), "same member") {
		t.Fatalf("want same-member error, got %v", err)
	}
}

func TestMatchLooksUpNamesWhenAPIOmitsThem(t *testing.T) {
	actual := britive.PolicyMembers{"users": {{ID: "u1"}}}
	r := &fakeResolver{ids: map[string]string{"users/alice": "u1"}}
	configured, _ := Parse(`{"users":[{"name":"alice"}]}`)

	got, err := Match(r, configured, actual)
	if err != nil || !got {
		t.Fatalf("want match, got %v, %v", got, err)
	}
	if r.calls != 1 {
		t.Fatalf("want 1 lookup, got %d", r.calls)
	}
}

func TestMatchTokensOnPolicyIsDrift(t *testing.T) {
	actual := britive.PolicyMembers{"users": {{ID: "u1", Name: "alice"}}, "tokens": {{ID: "k1", Name: "key"}}}
	configured, _ := Parse(`{"users":[{"name":"alice"}]}`)

	got, err := Match(&fakeResolver{}, configured, actual)
	if err != nil || got {
		t.Fatalf("want no match, got %v, %v", got, err)
	}
}

func TestRender(t *testing.T) {
	actual := britive.PolicyMembers{
		"users":             {{ID: "u2", Name: "bob"}, {ID: "u1", Name: "alice"}},
		"serviceIdentities": {{ID: "s1"}},
		"tags":              {},
	}
	got, err := Render(actual)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	want := `{"serviceIdentities":[{"id":"s1"}],"users":[{"name":"alice"},{"name":"bob"}]}`
	if got != want {
		t.Fatalf("want %s, got %s", want, got)
	}
}

func TestParseID(t *testing.T) {
	profileID, policyID, err := ParseID("p1/pol-1")
	if err != nil || profileID != "p1" || policyID != "pol-1" {
		t.Fatalf("unexpected result: %q %q %v", profileID, policyID, err)
	}
	for _, bad := range []string{"p1", "p1/", "/pol", "a/b/c", ""} {
		if _, _, err := ParseID(bad); err == nil {
			t.Errorf("want error for %q", bad)
		}
	}
}

func TestPrepareModes(t *testing.T) {
	cases := []struct {
		name, raw  string
		wantByName bool
	}{
		{"all names: sent by name", `{"users":[{"name":"alice"},{"name":"bob"}],"tags":[{"name":"ops"}]}`, true},
		{"all IDs: sent by ID", `{"users":[{"id":"u1"}],"tags":[{"id":"t1"}]}`, false},
		{"no members: by ID", `{}`, false},
	}
	for _, tc := range cases {
		members, byName, err := Prepare(tc.raw)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if byName != tc.wantByName {
			t.Errorf("%s: byName=%v", tc.name, byName)
		}
		if members == nil {
			t.Errorf("%s: no members returned", tc.name)
		}
	}

	_, _, err := Prepare(`{"users":[{"name":"alice"},{"id":"u3"}],"tags":[{"id":"t1"}]}`)
	want := "Members must be given all by name or all by ID. Britive does not accept a mix of names and IDs in one policy."
	if err == nil || err.Error() != want {
		t.Errorf("mixed: got %v, want %q", err, want)
	}
}
