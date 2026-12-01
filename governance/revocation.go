package governance

import "strings"

// RevocationRulePrefix is the rule-name prefix written by `boundary revoke`.
// A rule whose name starts with this prefix is a revocation.
const RevocationRulePrefix = "revoked:"

// HasRevocationRule reports whether any rule in the bundle is a revocation.
func HasRevocationRule(rules []StaticPolicyRule) bool {
	for _, r := range rules {
		if strings.HasPrefix(r.Name, RevocationRulePrefix) {
			return true
		}
	}
	return false
}
