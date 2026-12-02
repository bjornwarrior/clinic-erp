package queryutil

import "strings"

var likeEscaper = strings.NewReplacer(
	`\`, `\\`,
	`%`, `\%`,
	`_`, `\_`,
)

// EscapeLikePattern escapes PostgreSQL LIKE/ILIKE metacharacters (\, %, _)
// so user search inputs cannot trigger wildcard backtracking DoS.
func EscapeLikePattern(input string) string {
	return likeEscaper.Replace(strings.TrimSpace(input))
}

// SanitizeSort validates sortBy against a strict whitelist mapping and restricts
// sortOrder to "ASC" or "DESC". Unrecognized values fall back safely to defaults.
func SanitizeSort(sortBy, sortOrder string, allowedColumns map[string]string, defaultCol string) (column string, direction string) {
	column = defaultCol
	if mapped, ok := allowedColumns[strings.ToLower(strings.TrimSpace(sortBy))]; ok && mapped != "" {
		column = mapped
	}

	switch strings.ToUpper(strings.TrimSpace(sortOrder)) {
	case "DESC":
		direction = "DESC"
	default:
		direction = "ASC"
	}
	return column, direction
}
