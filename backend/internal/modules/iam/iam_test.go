package iam

import (
	"fmt"
	"testing"
	"time"
)

func TestAccessAndRefreshTokens(t *testing.T) {
	secret := "test-jwt-secret-key-for-unit-tests-only"
	token, err := GenerateAccessToken(secret, 15*time.Minute, "11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222", "superadmin")
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	claims, err := ParseAccessToken(secret, token)
	if err != nil {
		t.Fatalf("ParseAccessToken failed: %v", err)
	}
	if claims.Subject != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("unexpected sub: %s", claims.Subject)
	}
	if claims.SID != "22222222-2222-2222-2222-222222222222" {
		t.Fatalf("unexpected sid: %s", claims.SID)
	}
	if claims.Username != "superadmin" {
		t.Fatalf("unexpected username: %s", claims.Username)
	}

	if _, err := ParseAccessToken("wrong-secret", token); err == nil {
		t.Fatal("expected error when parsing token with wrong secret")
	}

	raw1, hash1, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}
	raw2, hash2, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}
	if raw1 == raw2 || hash1 == hash2 {
		t.Fatal("expected unique random refresh tokens and hashes")
	}
	if HashRefreshToken(raw1) != hash1 {
		t.Fatal("HashRefreshToken is not deterministic")
	}
}

func TestPermissionRegistryIntegrity(t *testing.T) {
	seen := make(map[string]struct{})
	for _, mod := range PermissionRegistry {
		if mod.Module == "" || len(mod.Resources) == 0 {
			t.Fatalf("invalid module entry: %+v", mod)
		}
		for _, res := range mod.Resources {
			if res.Resource == "" || len(res.Permissions) == 0 {
				t.Fatalf("invalid resource entry in module %s: %+v", mod.Module, res)
			}
			for _, perm := range res.Permissions {
				code := fmt.Sprintf("%s:%s:%s", mod.Module, res.Resource, perm.Action)
				if _, dup := seen[code]; dup {
					t.Fatalf("duplicate permission code in registry: %s", code)
				}
				seen[code] = struct{}{}
			}
		}
	}

	requiredSprint1Codes := []string{
		"iam:user:create", "iam:user:read", "iam:user:update", "iam:user:revoke_session",
		"iam:role:create", "iam:role:read", "iam:role:update", "iam:role:delete",
		"iam:session:read", "iam:session:revoke",
		"master:company:read", "master:outlet:create", "master:outlet:read", "master:outlet:update",
		"master:room:read", "master:device:read", "master:customer:read",
		"master:product:read", "master:service:read", "master:coa:read",
	}
	for _, code := range requiredSprint1Codes {
		if _, ok := seen[code]; !ok {
			t.Fatalf("missing required Sprint 1 permission %s in PermissionRegistry", code)
		}
	}
}

func TestResolveHighestScope(t *testing.T) {
	if got := resolveHighestScope([]string{ScopeSelf, ScopeOutlet}); got != ScopeOutlet {
		t.Fatalf("expected OUTLET, got %s", got)
	}
	if got := resolveHighestScope([]string{ScopeSelf, ScopeGlobal, ScopeOutlet}); got != ScopeGlobal {
		t.Fatalf("expected GLOBAL, got %s", got)
	}
	if got := resolveHighestScope([]string{ScopeSelf}); got != ScopeSelf {
		t.Fatalf("expected SELF, got %s", got)
	}
}
