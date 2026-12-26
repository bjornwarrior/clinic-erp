package iam

import "github.com/labstack/echo/v4"

// RegisterRoutes mounts all IAM & authentication routes under /api/v1.
func RegisterRoutes(v1 *echo.Group, svc *Service) {
	h := NewHandler(svc)
	authLimiter := NewAuthRateLimiter(svc.Config().RateLimitAuthRPM)

	// Public & authenticated auth/session lifecycle
	authGroup := v1.Group("/auth")
	authGroup.POST("/login", h.Login, authLimiter)
	authGroup.POST("/refresh", h.Refresh, authLimiter)
	authGroup.POST("/logout", h.Logout)

	authProtected := authGroup.Group("", svc.Authenticate)
	authProtected.GET("/me", h.Me)
	authProtected.GET("/me/sessions", h.ListMySessions)
	authProtected.DELETE("/me/sessions/:sessionId", h.RevokeMySession)

	// Protected IAM module routes
	iamGroup := v1.Group("/iam", svc.Authenticate)

	// Permissions & Roles (Filament Shield matrix)
	iamGroup.GET("/permissions/grouped", h.ListGroupedPermissions, svc.RequirePermission("iam:role:read"))
	iamGroup.GET("/roles", h.ListRoles, svc.RequirePermission("iam:role:read"))
	iamGroup.GET("/roles/:id", h.GetRole, svc.RequirePermission("iam:role:read"))
	iamGroup.POST("/roles", h.CreateRole, svc.RequirePermission("iam:role:create"))
	iamGroup.PUT("/roles/:id", h.UpdateRole, svc.RequirePermission("iam:role:update"))
	iamGroup.DELETE("/roles/:id", h.DeleteRole, svc.RequirePermission("iam:role:delete"))

	// Users & Multi-Outlet Role Assignment
	iamGroup.GET("/users", h.ListUsers, svc.RequirePermission("iam:user:read"))
	iamGroup.GET("/users/:id", h.GetUser, svc.RequirePermission("iam:user:read"))
	iamGroup.POST("/users", h.CreateUser, svc.RequirePermission("iam:user:create"))
	iamGroup.PUT("/users/:id", h.UpdateUser, svc.RequirePermission("iam:user:update"))
	iamGroup.GET("/users/:id/sessions", h.ListUserSessions, svc.RequirePermission("iam:user:read"))
	iamGroup.POST("/users/:id/revoke-sessions", h.RevokeAllUserSessions, svc.RequirePermission("iam:user:revoke_session"))

	// Outlet lookup for multi-outlet assignment dropdowns
	iamGroup.GET("/outlets", h.ListOutlets, svc.RequirePermission("iam:user:read"))

	// Compact active employee lookup for linking INTERNAL accounts
	iamGroup.GET("/employees/search", h.SearchEmployees, svc.RequirePermission("iam:user:read"))
}
