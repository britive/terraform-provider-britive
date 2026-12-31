package resources

import (
	"regexp"
	"strings"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Shared helpers for britive_permission_label, britive_application_security_policy and
// britive_application_security_policy_prioritization.

var hexColorRegex = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// optionalString maps an empty API string to null. Used for optional attributes whose
// schema rejects "" so null is the only way to express "not set".
func optionalString(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
}

// securityPolicyAppLocks serializes writes per application. Creating, updating or deleting
// a security policy changes the list that the order call rewrites, so policy writes and
// prioritization writes on the same application must not interleave.
var securityPolicyAppLocks sync.Map

func lockSecurityPolicyApp(appID string) func() {
	value, _ := securityPolicyAppLocks.LoadOrStore(appID, &sync.Mutex{})
	mutex := value.(*sync.Mutex)
	mutex.Lock()
	return mutex.Unlock
}

// lastPathSegment returns the part after the last "/" so a caller can pass either a bare
// Britive ID or a resource ID such as apps/{appId}/security-policies/{policyId}.
func lastPathSegment(id string) string {
	parts := strings.Split(id, "/")
	return parts[len(parts)-1]
}
