package queryutil

import "testing"

func TestEscapeLikePattern(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"admin", "admin"},
		{"  100%_test\\path  ", `100\%\_test\\path`},
		{"' OR 1=1 -- %_", `' OR 1=1 -- \%\_`},
		{"%%%", `\%\%\%`},
	}

	for _, tc := range cases {
		if got := EscapeLikePattern(tc.in); got != tc.want {
			t.Errorf("EscapeLikePattern(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitizeSort(t *testing.T) {
	allowed := map[string]string{
		"name":       "u.full_name",
		"created_at": "u.created_at",
	}

	col, dir := SanitizeSort("created_at", "desc", allowed, "u.created_at")
	if col != "u.created_at" || dir != "DESC" {
		t.Fatalf("unexpected result: col=%s dir=%s", col, dir)
	}

	col, dir = SanitizeSort("name; DROP TABLE iam.users;--", "ASC; DELETE", allowed, "u.created_at")
	if col != "u.created_at" || dir != "ASC" {
		t.Fatalf("expected safe fallback on injection attempt, got col=%s dir=%s", col, dir)
	}
}
