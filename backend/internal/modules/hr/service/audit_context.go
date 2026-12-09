package service

import "context"

type auditActorKey struct{}

func WithActor(ctx context.Context, actor AuditActor) context.Context {
	return context.WithValue(ctx, auditActorKey{}, actor)
}

func ActorFromContext(ctx context.Context) AuditActor {
	v := ctx.Value(auditActorKey{})
	if v == nil {
		return AuditActor{}
	}
	a, _ := v.(AuditActor)
	return a
}
