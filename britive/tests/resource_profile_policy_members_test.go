package tests

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// The policy members tests run as a delegated membership admin against fixed policies that
// already exist in the acceptance test tenant, so they need none of the BRITIVE_TOKEN setup the
// other acceptance tests use and never create or delete a profile or policy. They need only:
//
//	BRITIVE_DELEGATED_TOKEN   API token of a user with ApplicationProfileMembershipAdminRole and
//	                          ResourceProfileMembershipAdminRole on the policies below
//	BRITIVE_TENANT            the tenant, the same one the other acceptance tests use
//
// and are skipped when the token is not set. The tests change the policy's members and
// destroying the resource removes them, so the policy's original members are put back when each
// test ends.

// Fixed policies the delegated admin manages. They exist with these names in every acceptance
// test tenant; their IDs differ per tenant, so the tests look the IDs up by name.
const (
	pmApp            = "DO NOT DELETE - AWS TF Plugin"
	pmAppProfileName = "DO NOT DELETE - TF Delegated Members Profile"
	pmAppPolicyName  = "DO NOT DELETE - TF Delegated Members Policy"

	pmRMProfileName = "DO NOT DELETE - TF Delegated Members RM Profile"
	pmRMPolicyName  = "DO NOT DELETE - TF Delegated Members RM Policy"
)

// Members, the identities the other policy tests use.
const (
	pmUser1  = "britiveprovideracceptancetest"
	pmUser2  = "britiveprovideracceptancetest1"
	pmTag    = "britiveProviderAcceptanceTestTag"
	pmSI     = "britiveProviderAcceptanceTestSI"
	pmAI     = "DO_NOT_DELETE_AI_IDENTITY"
	pmNoUser = "britive-acceptance-test-no-such-user"
	pmNoName = "DO NOT CREATE - TF Delegated Members Missing"
)

// pmTarget is one way of pointing the resource at the policy.
type pmTarget struct {
	label string
	hcl   string
}

// pmBadTarget points at something that does not exist; the apply must fail with err.
type pmBadTarget struct {
	label string
	hcl   string
	err   string
}

// pmEnv holds what the steps need at run time.
type pmEnv struct {
	tenant, token string
	client        *britive.Client
	applicationID string
	profileID     string
	policyID      string
	user2ID       string
	tagID         string
	siID          string
	aiID          string
}

// policyMembersKind describes one members-only resource, so both resources run the same steps.
type policyMembersKind struct {
	resourceType string
	get          func(c *britive.Client, profileID, policyID string) (britive.PolicyMembers, error)
	update       func(c *britive.Client, profileID, policyID string, members britive.PolicyMembers) error
	// lookup finds the IDs of the fixed profile and policy (and application) by name, using the
	// same lookups as the provider.
	lookup func(env *pmEnv) error
	// targets lists every valid way to point at the policy; the first uses IDs only.
	targets func(env *pmEnv) []pmTarget
	// bad lists targets that do not exist.
	bad func(env *pmEnv) []pmBadTarget
}

func TestBritiveProfilePolicyMembers(t *testing.T) {
	testAccPolicyMembersScenarios(t, policyMembersKind{
		resourceType: "britive_profile_policy_members",
		get:          (*britive.Client).GetProfilePolicyMembers,
		update:       (*britive.Client).UpdateProfilePolicyMembers,
		lookup: func(env *pmEnv) error {
			var err error
			if env.applicationID, err = env.client.ResolveApplicationID(pmApp); err != nil {
				return err
			}
			if env.profileID, err = env.client.ResolveProfileID(env.applicationID, pmAppProfileName); err != nil {
				return err
			}
			env.policyID, err = env.client.ResolveProfilePolicyID(env.profileID, pmAppPolicyName)
			return err
		},
		targets: func(env *pmEnv) []pmTarget {
			appID := fmt.Sprintf("application_id = %q", env.applicationID)
			appName := fmt.Sprintf("application_name = %q", pmApp)
			profileID := fmt.Sprintf("profile_id = %q", env.profileID)
			profileName := fmt.Sprintf("profile_name = %q", pmAppProfileName)
			policyID := fmt.Sprintf("policy_id = %q", env.policyID)
			policyName := fmt.Sprintf("policy_name = %q", pmAppPolicyName)
			return []pmTarget{
				{"profile_id + policy_id", pmLines(profileID, policyID)},
				{"profile_id + policy_name", pmLines(profileID, policyName)},
				{"application_id + profile_name + policy_id", pmLines(appID, profileName, policyID)},
				{"application_id + profile_name + policy_name", pmLines(appID, profileName, policyName)},
				{"application_name + profile_name + policy_id", pmLines(appName, profileName, policyID)},
				{"application_name + profile_name + policy_name", pmLines(appName, profileName, policyName)},
			}
		},
		bad: func(env *pmEnv) []pmBadTarget {
			return []pmBadTarget{
				{"unknown application name", pmLines(fmt.Sprintf("application_name = %q", pmNoName),
					fmt.Sprintf("profile_name = %q", pmAppProfileName), fmt.Sprintf("policy_id = %q", env.policyID)),
					fmt.Sprintf("no application named %q", pmNoName)},
				{"unknown profile name", pmLines(fmt.Sprintf("application_name = %q", pmApp),
					fmt.Sprintf("profile_name = %q", pmNoName), fmt.Sprintf("policy_id = %q", env.policyID)),
					fmt.Sprintf("no profile named %q", pmNoName)},
				{"unknown policy name", pmLines(fmt.Sprintf("profile_id = %q", env.profileID),
					fmt.Sprintf("policy_name = %q", pmNoName)),
					fmt.Sprintf("no policy named %q", pmNoName)},
				{"unknown policy id", pmLines(fmt.Sprintf("profile_id = %q", env.profileID),
					`policy_id = "00000000-0000-0000-0000-000000000000"`),
					"Error Updating Policy Members"},
			}
		},
	})
}

func TestBritiveResourceManagerProfilePolicyMembers(t *testing.T) {
	testAccPolicyMembersScenarios(t, policyMembersKind{
		resourceType: "britive_resource_manager_profile_policy_members",
		get:          (*britive.Client).GetResourceManagerProfilePolicyMembers,
		update:       (*britive.Client).UpdateResourceManagerProfilePolicyMembers,
		lookup: func(env *pmEnv) error {
			var err error
			if env.profileID, err = env.client.ResolveResourceManagerProfileID(pmRMProfileName); err != nil {
				return err
			}
			env.policyID, err = env.client.ResolveResourceManagerProfilePolicyID(env.profileID, pmRMPolicyName)
			return err
		},
		targets: func(env *pmEnv) []pmTarget {
			profileID := fmt.Sprintf("profile_id = %q", env.profileID)
			profileName := fmt.Sprintf("profile_name = %q", pmRMProfileName)
			policyID := fmt.Sprintf("policy_id = %q", env.policyID)
			policyName := fmt.Sprintf("policy_name = %q", pmRMPolicyName)
			return []pmTarget{
				{"profile_id + policy_id", pmLines(profileID, policyID)},
				{"profile_id + policy_name", pmLines(profileID, policyName)},
				{"profile_name + policy_id", pmLines(profileName, policyID)},
				{"profile_name + policy_name", pmLines(profileName, policyName)},
			}
		},
		bad: func(env *pmEnv) []pmBadTarget {
			return []pmBadTarget{
				{"unknown profile name", pmLines(fmt.Sprintf("profile_name = %q", pmNoName),
					fmt.Sprintf("policy_id = %q", env.policyID)),
					fmt.Sprintf("no resource manager profile named %q", pmNoName)},
				{"unknown policy name", pmLines(fmt.Sprintf("profile_id = %q", env.profileID),
					fmt.Sprintf("policy_name = %q", pmNoName)),
					fmt.Sprintf("no policy named %q", pmNoName)},
				{"unknown policy id", pmLines(fmt.Sprintf("profile_id = %q", env.profileID),
					`policy_id = "00000000-0000-0000-0000-000000000000"`),
					"Error Updating Policy Members"},
			}
		},
	})
}

// testAccPolicyMembersScenarios runs every step against one members-only resource:
//
//   - Create with members by name, profile and policy by ID; the policy gets exactly those members.
//   - Import by ID; the imported state matches, members included.
//   - Every other ID/name combination for the profile and policy (and application): each is an
//     in-place update of the same policy, never a replace, and the members stay the same.
//   - Back to IDs only: in-place update, no replace.
//   - Members changed to a user, a tag, a service identity and an AI identity, all by ID.
//   - Same members in another order: no change to the policy.
//   - Members changed outside Terraform: the plan shows the drift; apply restores them.
//   - A member name that does not exist: the apply fails and the policy is unchanged.
//   - Names and IDs mixed: rejected before any API call; the policy is unchanged.
//   - Application, profile or policy names and IDs that do not exist: each apply fails with a
//     clear error and the managed policy is unchanged.
//   - Remove the resource: every member is removed from the policy.
//
// The policy's original members are restored at the end.
func testAccPolicyMembersScenarios(t *testing.T, kind policyMembersKind) {
	env := testAccPolicyMembersEnv(t, kind)
	address := kind.resourceType + ".new"
	targets := kind.targets(env)
	byID := targets[0].hcl
	byName := targets[len(targets)-1].hcl

	original, err := kind.get(env.client, env.profileID, env.policyID)
	if err != nil {
		t.Fatalf("reading the current members of policy %s: %v", env.policyID, err)
	}
	t.Cleanup(func() {
		if err := kind.update(env.client, env.profileID, env.policyID, original); err != nil {
			t.Errorf("restoring the original members of policy %s: %v", env.policyID, err)
		}
	})

	membersByName := pmJSON(map[string][]map[string]string{
		"users": {{"name": pmUser1}, {"name": pmUser2}},
		"tags":  {{"name": pmTag}},
	})
	membersByID := pmJSON(map[string][]map[string]string{
		"users":             {{"id": env.user2ID}},
		"tags":              {{"id": env.tagID}},
		"serviceIdentities": {{"id": env.siID}},
		"aiIdentities":      {{"id": env.aiID}},
	})
	membersByIDReordered := fmt.Sprintf("%q", fmt.Sprintf(
		`{"aiIdentities":[{"id":%q}],"serviceIdentities":[{"id":%q}],"users":[{"id":%q}],"tags":[{"id":%q}]}`,
		env.aiID, env.siID, env.user2ID, env.tagID))
	membersMixed := pmJSON(map[string][]map[string]string{
		"users": {{"id": env.user2ID}},
		"tags":  {{"name": pmTag}},
	})
	membersUnknown := pmJSON(map[string][]map[string]string{"users": {{"name": pmNoUser}}})

	wantByName := map[string][]string{"users": {pmUser1, pmUser2}, "tags": {pmTag}}
	wantByID := map[string][]string{"users": {pmUser2}, "tags": {pmTag}, "serviceIdentities": {pmSI}, "aiIdentities": {pmAI}}

	config := func(target, members string, extra ...string) string {
		return testAccPolicyMembersConfig(env, kind.resourceType, target, members, extra...)
	}
	checkMembers := func(want map[string][]string) resource.TestCheckFunc {
		return testAccCheckPolicyMembers(env, kind, want)
	}
	checkIDs := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(address, "id", env.profileID+"/"+env.policyID),
		resource.TestCheckResourceAttr(address, "profile_id", env.profileID),
		resource.TestCheckResourceAttr(address, "policy_id", env.policyID),
	)
	inPlace := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
	}
	noChanges := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}

	steps := []resource.TestStep{
		// Create: members by name, profile and policy by ID.
		{
			Config: config(byID, membersByName),
			Check:  resource.ComposeTestCheckFunc(checkIDs, checkMembers(wantByName)),
		},
		// Import by ID. Members are written by name in sorted order, so the state matches.
		{
			ResourceName:      address,
			ImportState:       true,
			ImportStateId:     env.profileID + "/" + env.policyID,
			ImportStateVerify: true,
		},
	}

	// Every other way to name the same policy: in-place update, IDs unchanged, members unchanged.
	switches := append(append([]pmTarget{}, targets[1:]...), targets[0])
	for _, target := range switches {
		steps = append(steps, resource.TestStep{
			Config:           config(target.hcl, membersByName),
			ConfigPlanChecks: inPlace,
			Check: resource.ComposeTestCheckFunc(
				checkIDs,
				checkMembers(wantByName),
				pmCheckTarget(address, target),
			),
		})
	}

	steps = append(steps,
		// Members by ID (a user, a tag, a service identity and an AI identity), with the policy
		// given by name.
		resource.TestStep{
			Config:           config(byName, membersByID),
			ConfigPlanChecks: inPlace,
			Check:            resource.ComposeTestCheckFunc(checkIDs, checkMembers(wantByID)),
		},
		// The same members in another order: the policy is not changed.
		resource.TestStep{
			Config: config(byName, membersByIDReordered),
			Check:  checkMembers(wantByID),
		},
		resource.TestStep{
			Config:           config(byName, membersByIDReordered),
			ConfigPlanChecks: noChanges,
		},
		// Drift: someone else replaces the members.
		resource.TestStep{
			PreConfig: func() {
				id, err := env.client.ResolvePolicyMemberID(britive.PolicyMemberTypeUsers, pmUser1)
				if err != nil {
					t.Fatalf("looking up user %q: %v", pmUser1, err)
				}
				members := britive.PolicyMembers{britive.PolicyMemberTypeUsers: {{ID: id}}}
				if err := kind.update(env.client, env.profileID, env.policyID, members); err != nil {
					t.Fatalf("changing members of policy %s: %v", env.policyID, err)
				}
			},
			Config:             config(byName, membersByIDReordered),
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
		},
		// Apply restores the configured members.
		resource.TestStep{
			Config: config(byName, membersByIDReordered),
			Check:  checkMembers(wantByID),
		},
		// A member name that does not exist: Britive rejects the request (members given only by
		// name are sent by name) and the policy is unchanged.
		resource.TestStep{
			Config:      config(byName, membersUnknown),
			ExpectError: regexp.MustCompile(`not valid:\s+\[` + regexp.QuoteMeta(pmNoUser) + `\]`),
		},
		resource.TestStep{
			Config:           config(byName, membersByIDReordered),
			ConfigPlanChecks: noChanges,
			Check:            checkMembers(wantByID),
		},
		// Names and IDs mixed: rejected before any API call; the policy is unchanged.
		resource.TestStep{
			Config:      config(byName, membersMixed),
			ExpectError: regexp.MustCompile(`all\s+by\s+name\s+or\s+all\s+by\s+ID`),
		},
		resource.TestStep{
			Config:           config(byName, membersByIDReordered),
			ConfigPlanChecks: noChanges,
			Check:            checkMembers(wantByID),
		},
	)

	// Targets that do not exist, as a second resource: each apply fails and the managed policy
	// keeps its members.
	for _, bad := range kind.bad(env) {
		extra := fmt.Sprintf(`
	resource "%s" "missing" {
		%s
		members = %s
	}
	`, kind.resourceType, bad.hcl, membersByName)
		steps = append(steps, resource.TestStep{
			Config:      config(byName, membersByIDReordered, extra),
			ExpectError: regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(bad.err), " ", `\s+`)),
		})
	}
	steps = append(steps,
		resource.TestStep{
			Config:           config(byName, membersByIDReordered),
			ConfigPlanChecks: noChanges,
			Check:            checkMembers(wantByID),
		},
		// Removing the resource removes every member from the policy.
		resource.TestStep{
			Config: config("", ""),
			Check: resource.ComposeTestCheckFunc(
				testAccCheckNotInState(address),
				checkMembers(map[string][]string{}),
			),
		},
	)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}

// testAccPolicyMembersEnv reads BRITIVE_DELEGATED_TOKEN and the tenant, looks up the IDs of the
// fixed profile and policy by name, and looks up the member IDs the steps use. It skips the test when the token is
// not set.
func testAccPolicyMembersEnv(t *testing.T, kind policyMembersKind) *pmEnv {
	t.Helper()
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance tests skipped unless env 'TF_ACC' set")
	}
	env := &pmEnv{
		tenant: os.Getenv("BRITIVE_TENANT"),
		token:  os.Getenv("BRITIVE_DELEGATED_TOKEN"),
	}
	if env.token == "" || env.tenant == "" {
		t.Skip("set BRITIVE_TENANT and BRITIVE_DELEGATED_TOKEN to run this test")
	}

	tenant := env.tenant
	if !strings.Contains(tenant, "://") {
		tenant = "https://" + tenant
	}
	client, err := britive.NewClient(strings.TrimSuffix(tenant, "/")+"/api", env.token, testVersion, 0)
	if err != nil {
		t.Fatalf("creating the delegated admin client: %v", err)
	}
	env.client = client

	if err := kind.lookup(env); err != nil {
		t.Fatalf("finding the test profile and policy by name as the delegated admin (they must exist in "+
			"every test tenant with the names in this file): %v", err)
	}
	if env.user2ID, err = client.ResolvePolicyMemberID(britive.PolicyMemberTypeUsers, pmUser2); err != nil {
		t.Fatalf("looking up user %q: %v", pmUser2, err)
	}
	if env.tagID, err = client.ResolvePolicyMemberID(britive.PolicyMemberTypeTags, pmTag); err != nil {
		t.Fatalf("looking up tag %q: %v", pmTag, err)
	}
	if env.siID, err = client.ResolvePolicyMemberID(britive.PolicyMemberTypeServiceIdentities, pmSI); err != nil {
		t.Fatalf("looking up service identity %q: %v", pmSI, err)
	}
	if env.aiID, err = client.ResolvePolicyMemberID(britive.PolicyMemberTypeAIIdentities, pmAI); err != nil {
		t.Fatalf("looking up AI identity %q: %v", pmAI, err)
	}
	return env
}

// pmCheckTarget checks that the name and ID arguments in state are the ones the step set.
func pmCheckTarget(address string, target pmTarget) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		attrs := s.RootModule().Resources[address].Primary.Attributes
		for _, attr := range []string{"application_id", "application_name", "profile_name", "policy_name"} {
			set := strings.Contains(target.hcl, attr+" ")
			if set != (attrs[attr] != "") {
				return fmt.Errorf("%s (%s): %s in state is %q", address, target.label, attr, attrs[attr])
			}
		}
		return nil
	}
}

// testAccPolicyMembersConfig returns the provider block and, unless target is empty, the members
// resource plus any extra blocks. The provider settings are written into the config, so
// BRITIVE_TOKEN is never used.
func testAccPolicyMembersConfig(env *pmEnv, resourceType, target, members string, extra ...string) string {
	config := fmt.Sprintf(`
	provider "britive" {
		tenant = %q
		token  = %q
	}
	`, env.tenant, env.token)
	if target == "" {
		return config
	}
	return config + fmt.Sprintf(`
	resource "%s" "new" {
		%s
		members = %s
	}
	`, resourceType, target, members) + strings.Join(extra, "\n")
}

// testAccCheckPolicyMembers reads the policy through the API and checks that it has exactly the
// wanted members, by name.
func testAccCheckPolicyMembers(env *pmEnv, kind policyMembersKind, want map[string][]string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		actual, err := kind.get(env.client, env.profileID, env.policyID)
		if err != nil {
			return fmt.Errorf("reading members of policy %s: %w", env.policyID, err)
		}
		got := map[string][]string{}
		for memberType, members := range actual {
			for _, m := range members {
				got[memberType] = append(got[memberType], m.Name)
			}
			sort.Strings(got[memberType])
		}
		if !reflect.DeepEqual(got, want) {
			return fmt.Errorf("policy %s members: got %v, want %v", env.policyID, got, want)
		}
		return nil
	}
}

// testAccCheckNotInState checks that a resource is no longer in state.
func testAccCheckNotInState(address string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if _, ok := s.RootModule().Resources[address]; ok {
			return fmt.Errorf("%s is still in state", address)
		}
		return nil
	}
}

// pmJSON writes members as a quoted HCL string. Members by name are sorted, so the value matches
// what an import writes to state.
func pmJSON(members map[string][]map[string]string) string {
	for _, items := range members {
		sort.Slice(items, func(i, j int) bool { return items[i]["name"] < items[j]["name"] })
	}
	b, _ := json.Marshal(members)
	return fmt.Sprintf("%q", string(b))
}

func pmLines(lines ...string) string {
	return strings.Join(lines, "\n\t\t")
}

// placeholderProvider lets the validation tests plan without any credentials; they never call
// the API.
const placeholderProvider = `
	provider "britive" {
		tenant = "example.invalid"
		token  = "placeholder"
	}
`

// TestBritiveProfilePolicyMembersInvalid checks plan-time validation. It needs no credentials.
func TestBritiveProfilePolicyMembersInvalid(t *testing.T) {
	const target = `profile_id = "placeholder-profile"
		policy_id  = "placeholder-policy"`
	const someMembers = `jsonencode({ users = [{ name = "alice" }] })`

	type invalidCase struct {
		name   string
		target string
		member string
		err    string
	}
	memberCases := []invalidCase{
		{"empty list", target, `jsonencode({ users = [] })`, `The members list is empty. Add at least one member`},
		{"empty object", target, `jsonencode({})`, `The members list is empty. Add at least one member`},
		{"not JSON", target, `"users=alice"`, `members must be a JSON object`},
		{"list instead of object", target, `jsonencode([{ name = "alice" }])`, `members must be a JSON object`},
		{"unknown type", target, `jsonencode({ groups = [{ name = "a" }] })`, `"groups" is not a supported member type. Use users, tags, serviceIdentities, aiIdentities.`},
		{"tokens not allowed", target, `jsonencode({ tokens = [{ id = "t1" }] })`, `"tokens" is not a supported member type.`},
		{"id and name", target, `jsonencode({ users = [{ id = "u1", name = "alice" }] })`, `users[0] has both "id" and "name". Give only one of them.`},
		{"neither id nor name", target, `jsonencode({ users = [{ name = "" }] })`, `users[0] has no "id" or "name". Give one of them.`},
		{"unknown field", target, `jsonencode({ users = [{ email = "a@b.c" }] })`, `users[0] has an unsupported field "email". Each member takes only "id" or "name".`},
		{"duplicate name", target, `jsonencode({ users = [{ name = "alice" }, { name = "alice" }] })`, `users[1]: name "alice" is listed more than once. List each member only once.`},
		{"names and IDs mixed", target, `jsonencode({ users = [{ name = "alice" }], tags = [{ id = "t1" }] })`,
			`Members must be given all by name or all by ID. Britive does not accept a mix of names and IDs in one policy.`},
		{"duplicate id", target, `jsonencode({ tags = [{ id = "t1" }, { id = "t1" }] })`, `tags[1]: id "t1" is listed more than once.`},
		{"empty profile_id", `profile_id = ""
		policy_id  = "placeholder-policy"`, someMembers, `profile_id`},
		{"no profile", `policy_id = "placeholder-policy"`, someMembers, `Set profile_id or profile_name`},
		{"no policy", `profile_id = "placeholder-profile"`, someMembers, `Set policy_id or policy_name`},
		{"profile id and name", `profile_id   = "placeholder-profile"
		profile_name = "Admin"
		policy_id    = "placeholder-policy"`, someMembers, `Set either profile_id or profile_name, not both`},
		{"policy id and name", `profile_id  = "placeholder-profile"
		policy_id   = "placeholder-policy"
		policy_name = "Oncall"`, someMembers, `Set either policy_id or policy_name, not both`},
	}
	appOnlyCases := []invalidCase{
		{"profile name without application", `profile_name = "Admin"
		policy_id    = "placeholder-policy"`, someMembers, `Set application_id or application_name with profile_name`},
		{"application id and name", `application_id   = "a1"
		application_name = "AWS"
		profile_name     = "Admin"
		policy_id        = "placeholder-policy"`, someMembers, `Set either application_id or application_name, not both`},
		{"application with profile_id", `application_id = "a1"
		profile_id     = "placeholder-profile"
		policy_id      = "placeholder-policy"`, someMembers, `used only with profile_name`},
	}

	step := func(resourceType string, tc invalidCase) resource.TestStep {
		return resource.TestStep{
			Config: placeholderProvider + fmt.Sprintf(`
	# %s
	resource "%s" "invalid" {
		%s
		members = %s
	}
	`, tc.name, resourceType, tc.target, tc.member),
			PlanOnly: true,
			// Terraform wraps long messages, so any whitespace may separate the words.
			ExpectError: regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(tc.err), " ", `\s+`)),
		}
	}

	var steps []resource.TestStep
	for _, tc := range memberCases {
		steps = append(steps,
			step("britive_profile_policy_members", tc),
			step("britive_resource_manager_profile_policy_members", tc))
	}
	for _, tc := range appOnlyCases {
		steps = append(steps, step("britive_profile_policy_members", tc))
	}
	steps = append(steps, resource.TestStep{
		Config: placeholderProvider + `
	resource "britive_resource_manager_profile_policy_members" "invalid" {
		application_id = "a1"
		profile_name   = "RM"
		policy_id      = "placeholder-policy"
		members        = jsonencode({ users = [{ name = "alice" }] })
	}
	`,
		PlanOnly:    true,
		ExpectError: regexp.MustCompile(`application_id`),
	})
	for _, resourceType := range []string{"britive_profile_policy_members", "britive_resource_manager_profile_policy_members"} {
		steps = append(steps, resource.TestStep{
			Config: placeholderProvider + fmt.Sprintf(`
	resource "%s" "invalid" {
		profile_id = "placeholder-profile"
		policy_id  = "placeholder-policy"
	}
	`, resourceType),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`The argument "members" is required`),
		})
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}

// TestBritiveProfilePolicyMembersImportInvalidID checks that a badly formed import ID fails. It
// needs no credentials.
func TestBritiveProfilePolicyMembersImportInvalidID(t *testing.T) {
	var steps []resource.TestStep
	for _, resourceType := range []string{"britive_profile_policy_members", "britive_resource_manager_profile_policy_members"} {
		for _, id := range []string{"only-profile", "profile/", "a/b/c"} {
			steps = append(steps, resource.TestStep{
				Config: placeholderProvider + fmt.Sprintf(`
	resource "%s" "imported" {
		profile_id = "placeholder-profile"
		policy_id  = "placeholder-policy"
		members    = jsonencode({ users = [{ name = "alice" }] })
	}
	`, resourceType),
				ResourceName:  resourceType + ".imported",
				ImportState:   true,
				ImportStateId: id,
				ExpectError:   regexp.MustCompile(`import ID must be <profile_id>/<policy_id>`),
			})
		}
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}
