// Package policymembers holds the members logic shared by the members-only resources for
// application profile policies and resource manager profile policies.
//
// Members are written in the same JSON format as britive_profile_policy, for example
// {"users":[{"name":"alice"}],"tags":[{"id":"abc123"}]}. Each member is given by name or by ID.
// The members API takes IDs only, so names are looked up before each update.
package policymembers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/britive/terraform-provider-britive/britive-client-go"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Resolver looks up the ID of a member by its name.
type Resolver interface {
	ResolvePolicyMemberID(memberType, name string) (string, error)
}

// configMemberTypes are the member types a configuration may use. tokens is always sent empty.
var configMemberTypes = []string{
	britive.PolicyMemberTypeUsers,
	britive.PolicyMemberTypeTags,
	britive.PolicyMemberTypeServiceIdentities,
	britive.PolicyMemberTypeAIIdentities,
}

// Parse reads and validates a members JSON string. Each member must have exactly one of "id"
// or "name", and a member may not appear twice.
func Parse(raw string) (britive.PolicyMembers, error) {
	var decoded map[string][]map[string]string
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return nil, errors.New(`members must be a JSON object of member lists, for example {"users":[{"name":"alice"}]}.`)
	}

	members := britive.PolicyMembers{}
	for memberType, items := range decoded {
		if !isConfigMemberType(memberType) {
			return nil, fmt.Errorf("%q is not a supported member type. Use %s.",
				memberType, strings.Join(configMemberTypes, ", "))
		}
		seen := map[string]bool{}
		for i, item := range items {
			member, err := parseMember(item)
			if err != nil {
				return nil, fmt.Errorf("%s[%d] %s", memberType, i, err)
			}
			key := "id:" + member.ID
			if member.ID == "" {
				key = "name:" + member.Name
			}
			if seen[key] {
				return nil, fmt.Errorf("%s[%d]: %s is listed more than once. List each member only once.", memberType, i, describe(member))
			}
			seen[key] = true
			members[memberType] = append(members[memberType], member)
		}
	}
	return members, nil
}

// Count returns the number of members across all member types.
func Count(members britive.PolicyMembers) int {
	total := 0
	for _, items := range members {
		total += len(items)
	}
	return total
}

// CheckOneStyle returns an error when members are given partly by name and partly by ID. The
// Britive API takes all names or all IDs, never a mix.
func CheckOneStyle(members britive.PolicyMembers) error {
	names, ids := false, false
	for _, items := range members {
		for _, m := range items {
			if m.ID != "" {
				ids = true
			} else {
				names = true
			}
		}
	}
	if names && ids {
		return errors.New("Members must be given all by name or all by ID. Britive does not accept a mix of names and IDs in one policy.")
	}
	return nil
}

// Resolve returns a copy of members in which every member given by name also carries its ID.
// All lookups run, and every failure is reported together.
func Resolve(resolver Resolver, members britive.PolicyMembers) (britive.PolicyMembers, error) {
	return ResolveWithKnown(resolver, members, nil)
}

// ResolveWithKnown is Resolve, but first takes IDs from known, the policy's current members as
// the API returned them, so only names that are not on the policy yet are looked up.
func ResolveWithKnown(resolver Resolver, members, known britive.PolicyMembers) (britive.PolicyMembers, error) {
	resolved := britive.PolicyMembers{}
	var errs []error
	for _, memberType := range configMemberTypes {
		seen := map[string]britive.PolicyMember{}
		for _, member := range members[memberType] {
			configured := member
			if member.ID == "" {
				for _, k := range known[memberType] {
					if k.Name == member.Name && k.ID != "" {
						member.ID = k.ID
						break
					}
				}
			}
			if member.ID == "" {
				id, err := resolver.ResolvePolicyMemberID(memberType, member.Name)
				if err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", memberType, err))
					continue
				}
				member.ID = id
			}
			// The same member may be listed once by name and once by ID; only the lookup shows it.
			if first, ok := seen[member.ID]; ok {
				errs = append(errs, fmt.Errorf("%s: %s and %s are the same member; list it once",
					memberType, describe(first), describe(configured)))
				continue
			}
			seen[member.ID] = configured
			resolved[memberType] = append(resolved[memberType], member)
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return resolved, nil
}

// Match reports whether the configured members are the same set as the members the API
// returned. A configured name matches an API member with that name; otherwise the name is
// looked up and compared by ID.
func Match(resolver Resolver, configured, actual britive.PolicyMembers) (bool, error) {
	for _, memberType := range britive.PolicyMemberTypes {
		want := configured[memberType]
		got := actual[memberType]
		if len(want) != len(got) {
			return false, nil
		}
		if len(want) == 0 {
			continue
		}

		ids := map[string]bool{}
		nameToID := map[string]string{}
		for _, m := range got {
			ids[m.ID] = true
			if m.Name != "" {
				nameToID[m.Name] = m.ID
			}
		}

		matched := map[string]bool{}
		for _, m := range want {
			id := m.ID
			if id == "" {
				var ok bool
				id, ok = nameToID[m.Name]
				if !ok {
					// Not an exact match: look the name up, so a name the lookup accepts in
					// another form (for example with different capitals) still matches. A name
					// that no longer exists is a change, not an error, so the plan can fix it.
					resolvedID, err := resolver.ResolvePolicyMemberID(memberType, m.Name)
					if err != nil {
						return false, nil
					}
					id = resolvedID
				}
			}
			if !ids[id] || matched[id] {
				return false, nil
			}
			matched[id] = true
		}
	}
	return true, nil
}

// Render writes the members the API returned as a members JSON string: each member by name
// when the API gave one, otherwise by ID. Empty member types are left out, and members are
// sorted so the output is stable.
func Render(actual britive.PolicyMembers) (string, error) {
	out := map[string][]map[string]string{}
	for _, memberType := range britive.PolicyMemberTypes {
		items := actual[memberType]
		if len(items) == 0 {
			continue
		}
		rendered := make([]map[string]string, 0, len(items))
		for _, m := range items {
			if m.Name != "" {
				rendered = append(rendered, map[string]string{"name": m.Name})
			} else {
				rendered = append(rendered, map[string]string{"id": m.ID})
			}
		}
		sort.Slice(rendered, func(i, j int) bool {
			return sortKey(rendered[i]) < sortKey(rendered[j])
		})
		out[memberType] = rendered
	}

	b, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func parseMember(item map[string]string) (britive.PolicyMember, error) {
	for key := range item {
		if key != "id" && key != "name" {
			return britive.PolicyMember{}, fmt.Errorf(`has an unsupported field %q. Each member takes only "id" or "name".`, key)
		}
	}
	id := strings.TrimSpace(item["id"])
	name := strings.TrimSpace(item["name"])
	switch {
	case id != "" && name != "":
		return britive.PolicyMember{}, errors.New(`has both "id" and "name". Give only one of them.`)
	case id == "" && name == "":
		return britive.PolicyMember{}, errors.New(`has no "id" or "name". Give one of them.`)
	}
	return britive.PolicyMember{ID: id, Name: name}, nil
}

func isConfigMemberType(memberType string) bool {
	for _, t := range configMemberTypes {
		if t == memberType {
			return true
		}
	}
	return false
}

func describe(m britive.PolicyMember) string {
	if m.ID != "" {
		return fmt.Sprintf("id %q", m.ID)
	}
	return fmt.Sprintf("name %q", m.Name)
}

func sortKey(item map[string]string) string {
	if name, ok := item["name"]; ok {
		return "0" + name
	}
	return "1" + item["id"]
}

// Prepare reads a members JSON string and decides how to send it. The members API takes either
// all names (with the policy addressed by name) or all IDs, never a mix:
//
//   - every member by name: the names are sent as they are and Britive looks them up, so no
//     lookups are made however many members there are (byName is true);
//   - every member by ID, or no members: the IDs are sent as they are;
//   - names and IDs mixed: an error, before any API call.
func Prepare(raw string) (members britive.PolicyMembers, byName bool, err error) {
	parsed, err := Parse(raw)
	if err != nil {
		return nil, false, err
	}
	if err := CheckOneStyle(parsed); err != nil {
		return nil, false, err
	}
	for _, items := range parsed {
		for _, m := range items {
			return parsed, m.ID == "", nil
		}
	}
	return parsed, false, nil
}

// StateValue returns the members value to keep in state. The current value is kept when it
// matches the policy, so the user's formatting and name/ID choice do not cause a diff. Otherwise
// the policy's members are rendered by name.
func StateValue(resolver Resolver, current types.String, actual britive.PolicyMembers) (types.String, error) {
	if !current.IsNull() && !current.IsUnknown() {
		if configured, err := Parse(current.ValueString()); err == nil {
			same, err := Match(resolver, configured, actual)
			if err != nil {
				return current, err
			}
			if same {
				return current, nil
			}
		}
	}

	rendered, err := Render(actual)
	if err != nil {
		return current, err
	}
	return types.StringValue(rendered), nil
}

// GenerateID returns the resource ID, <profile_id>/<policy_id>.
func GenerateID(profileID, policyID string) string {
	return profileID + "/" + policyID
}

// ParseID splits a resource ID into its profile ID and policy ID.
func ParseID(id string) (string, string, error) {
	parts := strings.Split(id, "/")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return "", "", fmt.Errorf("import ID must be <profile_id>/<policy_id>, got %q", id)
	}
	return parts[0], parts[1], nil
}

// RequiresReplaceIfNameChanged replaces the resource when a name that is already in state is
// changed in the config, or becomes unknown. A name added where state has none (after an import,
// or when switching from an ID to a name) does not replace: the resource checks at apply that
// the name points at the policy it already manages.
func RequiresReplaceIfNameChanged() planmodifier.String {
	return stringplanmodifier.RequiresReplaceIf(
		func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
			resp.RequiresReplace = !req.StateValue.IsNull() && !req.ConfigValue.IsNull() &&
				(req.ConfigValue.IsUnknown() || !req.ConfigValue.Equal(req.StateValue))
		},
		"Changing the name points the resource at another policy and replaces it.",
		"Changing the name points the resource at another policy and replaces it.",
	)
}

// IsSet reports whether a config or plan value has a known, non-empty value.
func IsSet(v types.String) bool {
	return !v.IsNull() && !v.IsUnknown() && v.ValueString() != ""
}

// ValidateIDOrName checks that exactly one of an ID attribute and its name attribute is set,
// with a message that names both. what is the thing they identify, for example "profile".
func ValidateIDOrName(diags *diag.Diagnostics, what, idAttr string, id types.String, nameAttr string, name types.String) {
	title := strings.ToUpper(what[:1]) + what[1:]
	switch {
	case id.IsNull() && name.IsNull():
		diags.AddAttributeError(path.Root(idAttr), "Missing "+title,
			fmt.Sprintf("Set %s or %s to choose the %s.", idAttr, nameAttr, what))
	case !id.IsNull() && !name.IsNull():
		diags.AddAttributeError(path.Root(idAttr), "Conflicting "+title+" Arguments",
			fmt.Sprintf("Set either %s or %s, not both.", idAttr, nameAttr))
	}
}
