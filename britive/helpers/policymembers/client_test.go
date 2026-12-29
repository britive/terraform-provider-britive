package policymembers

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/britive/terraform-provider-britive/britive-client-go"
)

// TestClientRequests checks the members calls against the request shapes captured from the
// Britive UI: PATCH .../members with all five lists, IDs only.
func TestClientRequests(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		if r.Method == http.MethodPatch {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write([]byte(`{"id":"pol1","name":"P","members":{"users":[{"id":"u1","name":"alice"}]}}`))
	}))
	defer server.Close()

	c, err := britive.NewClient(server.URL+"/api", "token", "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	// NewClient keeps its HTTP client across calls; point this test's client at the server.
	c.APIBaseURL = server.URL + "/api"

	members := britive.PolicyMembers{
		"users": {{ID: "u1", Name: "alice"}, {ID: "u2"}},
		"tags":  {{ID: "t1"}},
	}
	const wantBody = `{"members":{"aiIdentities":[],"serviceIdentities":[],"tags":[{"id":"t1"}],"tokens":[],"users":[{"id":"u1"},{"id":"u2"}]}}`

	cases := []struct {
		name     string
		call     func() error
		wantPath string
	}{
		{"app update", func() error { return c.UpdateProfilePolicyMembers("p1", "pol1", members) },
			"/api/profile-policies/p1/policies/pol1/members"},
		{"rm update", func() error { return c.UpdateResourceManagerProfilePolicyMembers("p1", "pol1", members) },
			"/api/resource-manager/profiles/p1/policies/pol1/members"},
	}
	for _, tc := range cases {
		if err := tc.call(); err != nil {
			t.Fatalf("%s: %s", tc.name, err)
		}
		if gotMethod != http.MethodPatch || gotPath != tc.wantPath || gotBody != wantBody {
			t.Errorf("%s: got %s %s %s", tc.name, gotMethod, gotPath, gotBody)
		}
	}

	// By name: the policy name is in the URL and the members are sent by name.
	byName := britive.PolicyMembers{"users": {{Name: "alice"}, {Name: "bob"}}, "tags": {{Name: "ops"}}}
	if err := c.UpdateProfilePolicyMembersByName("p1", "On call", byName); err != nil {
		t.Fatalf("app update by name: %s", err)
	}
	const wantByName = `{"members":{"aiIdentities":[],"serviceIdentities":[],"tags":[{"name":"ops"}],"tokens":[],"users":[{"name":"alice"},{"name":"bob"}]}}`
	if gotPath != "/api/profile-policies/p1/policies/On call/members" || gotBody != wantByName {
		t.Errorf("app update by name: got %s %s", gotPath, gotBody)
	}

	// Mixed: each member is sent as given, so Britive can reject the mix with its own error.
	mixed := britive.PolicyMembers{"users": {{Name: "alice"}, {ID: "u2"}}}
	if err := c.UpdateProfilePolicyMembers("p1", "pol1", mixed); err != nil {
		t.Fatalf("app update mixed: %s", err)
	}
	if want := `{"members":{"aiIdentities":[],"serviceIdentities":[],"tags":[],"tokens":[],"users":[{"name":"alice"},{"id":"u2"}]}}`; gotBody != want {
		t.Errorf("app update mixed: got %s", gotBody)
	}
	if err := c.UpdateResourceManagerProfilePolicyMembersByName("p1", "On call", britive.PolicyMembers{"users": {{Name: "alice"}}}); err != nil ||
		gotPath != "/api/resource-manager/profiles/p1/policies/On call/members" ||
		gotBody != `{"members":{"aiIdentities":[],"serviceIdentities":[],"tags":[],"tokens":[],"users":[{"name":"alice"}]}}` {
		t.Errorf("rm update by name: %v %s %s", err, gotPath, gotBody)
	}

	got, err := c.GetProfilePolicyMembers("p1", "pol1")
	if err != nil || gotPath != "/api/paps/p1/policies/pol1" || got["users"][0].Name != "alice" {
		t.Errorf("app get: %v %s %+v", err, gotPath, got)
	}
	if name, _, err := c.GetProfilePolicyNameAndMembers("p1", "pol1"); err != nil || name != "P" {
		t.Errorf("app get name: %q %v", name, err)
	}
	_, err = c.GetResourceManagerProfilePolicyMembers("p1", "pol1")
	if err != nil || gotPath != "/api/resource-manager/profiles/p1/policies/pol1" {
		t.Errorf("rm get: %v %s", err, gotPath)
	}
}

// TestClientEmptyUpdateAndErrors checks the calls Delete relies on: an empty member list is sent
// as five empty lists, and a 404 keeps the backend message while still matching ErrNotFound, so
// Delete can ignore a policy that is already gone.
func TestClientEmptyUpdateAndErrors(t *testing.T) {
	var gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		switch r.URL.Path {
		case "/api/profile-policies/p1/policies/gone/members":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"status":404,"errorCode":"E1004","message":"URL not found"}`))
		case "/api/profile-policies/p1/policies/denied/members":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"status":403,"errorCode":"E1000","message":"Access denied."}`))
		case "/api/profile-policies/p1/policies/mixed/members":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"status":400,"errorCode":"PP-0005","message":"Inconsistent request. Please provide either names or ids for all members, roles and permissions"}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()

	c, err := britive.NewClient(server.URL+"/api", "token", "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	c.APIBaseURL = server.URL + "/api"

	if err := c.UpdateProfilePolicyMembers("p1", "pol1", britive.PolicyMembers{}); err != nil {
		t.Fatalf("empty update: %s", err)
	}
	const wantEmpty = `{"members":{"aiIdentities":[],"serviceIdentities":[],"tags":[],"tokens":[],"users":[]}}`
	if gotBody != wantEmpty {
		t.Errorf("empty update body: got %s, want %s", gotBody, wantEmpty)
	}

	err = c.UpdateProfilePolicyMembers("p1", "gone", britive.PolicyMembers{})
	if !errors.Is(err, britive.ErrNotFound) {
		t.Errorf("404: want ErrNotFound, got %v", err)
	}
	if err == nil || err.Error() != "E1004: URL not found" {
		t.Errorf("404: want backend message, got %v", err)
	}

	err = c.UpdateProfilePolicyMembers("p1", "denied", britive.PolicyMembers{})
	if err == nil || err.Error() != "E1000: Access denied." || errors.Is(err, britive.ErrNotFound) {
		t.Errorf("403: want backend message only, got %v", err)
	}

	mixed := britive.PolicyMembers{"users": {{Name: "alice"}, {ID: "u2"}}}
	err = c.UpdateProfilePolicyMembers("p1", "mixed", mixed)
	if err == nil || err.Error() != "PP-0005: Inconsistent request. Please provide either names or ids for all members, roles and permissions" {
		t.Errorf("mixed: want backend message, got %v", err)
	}
}

// TestClientNameLookups checks the profile and policy name lookups: exact match among
// "contains" search results, an error for duplicate names, and names with spaces in the URL.
func TestClientNameLookups(t *testing.T) {
	var gotURI string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURI = r.URL.RequestURI()
		switch r.URL.Path {
		case "/api/resource-manager/profiles":
			data := `{"id":"rp1","name":"RM Prof"},{"id":"rp2","name":"RM Prof Two"}`
			if r.URL.Query().Get("searchText") == "rm prof" {
				data = `{"id":"rp1","name":"RM Prof"}`
			}
			if r.URL.Query().Get("searchText") == "Dup" {
				data = `{"id":"d1","name":"Dup"},{"id":"d2","name":"Dup"}`
			}
			_, _ = w.Write([]byte(`{"count":2,"page":0,"size":100,"data":[` + data + `]}`))
		case "/api/paps/p1/policies/Pol One", "/api/resource-manager/profiles/rp1/policies/RM Pol":
			_, _ = w.Write([]byte(`{"id":"pol1","name":"Pol One"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c, err := britive.NewClient(server.URL+"/api", "token", "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	c.APIBaseURL = server.URL + "/api"

	if id, err := c.ResolveResourceManagerProfileID("RM Prof"); err != nil || id != "rp1" {
		t.Errorf("RM profile exact match: got %q, %v", id, err)
	}
	if id, err := c.ResolveResourceManagerProfileID("rm prof"); err != nil || id != "rp1" {
		t.Errorf("RM profile with other capitals: got %q, %v", id, err)
	}
	if _, err := c.ResolveResourceManagerProfileID("Dup"); err == nil {
		t.Error("RM profile duplicate name: want error")
	}
	if _, err := c.ResolveResourceManagerProfileID("Missing"); err == nil {
		t.Error("RM profile missing: want error")
	}

	if id, err := c.ResolveProfilePolicyID("p1", "Pol One"); err != nil || id != "pol1" {
		t.Errorf("app policy by name: got %q, %v (request %s)", id, err, gotURI)
	}
	if gotURI != "/api/paps/p1/policies/Pol%20One?compactResponse=true" {
		t.Errorf("app policy URL: got %s", gotURI)
	}
	if id, err := c.ResolveResourceManagerProfilePolicyID("rp1", "RM Pol"); err != nil || id != "pol1" {
		t.Errorf("RM policy by name: got %q, %v", id, err)
	}
	if _, err := c.ResolveProfilePolicyID("p1", "Nope"); err == nil || err.Error() != `no policy named "Nope" in profile p1` {
		t.Errorf("missing policy: got %v", err)
	}
}
