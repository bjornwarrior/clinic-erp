package pdf

import "strings"

// SanitizeFilename builds a safe ASCII PDF filename from document metadata.
// Every character outside [A-Za-z0-9_-] (including dots, slashes, quotes,
// control characters and CR/LF) is replaced, so path traversal and header
// injection are impossible. The result is length-limited and ends in ".pdf".
func SanitizeFilename(parts ...string) string {
	var b strings.Builder
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('-')
		}
		for _, r := range part {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
				b.WriteRune(r)
			default:
				b.WriteByte('-')
			}
		}
	}
	base := b.String()
	for strings.Contains(base, "--") {
		base = strings.ReplaceAll(base, "--", "-")
	}
	base = strings.Trim(base, "-_ ")
	if len(base) > 120 {
		base = strings.Trim(base[:120], "-_ ")
	}
	if base == "" {
		base = "dokumen"
	}
	return base + ".pdf"
}
