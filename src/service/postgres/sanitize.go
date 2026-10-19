package postgres

import "strings"

// maxSafeIDLen is the maximum length of a SafeID result.
// Postgres identifiers are truncated at NAMEDATALEN-1 (typically 63 bytes).
// Callers prefix the id with "p_" (2) or "db_" (3), so we keep at most 60
// bytes so "db_"+SafeID stays within 63.
const maxSafeIDLen = 60

// SafeID returns projectID with non-alphanumeric characters removed, lowercased,
// then truncated to maxSafeIDLen. Truncation is deterministic: it keeps the
// leading alphanumeric characters only (no hashing). Empty or
// all-non-alphanumeric input yields "".
//
// Lowercasing is required so role/database names in unquoted DSNs match
// Postgres identifier folding (connection URIs do not quote identifiers).
//
// The result is the suffix for role (p_<SafeID>) and database (db_<SafeID>)
// names. Provisioner implementations reject an empty SafeID.
func SafeID(projectID string) string {
	var b strings.Builder
	b.Grow(min(len(projectID), maxSafeIDLen))
	for _, r := range projectID {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteByte(byte(r))
		case r >= 'A' && r <= 'Z':
			b.WriteByte(byte(r - 'A' + 'a'))
		case r >= '0' && r <= '9':
			b.WriteByte(byte(r))
		default:
			continue
		}
		if b.Len() >= maxSafeIDLen {
			break
		}
	}
	return b.String()
}
