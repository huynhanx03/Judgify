package localization

import (
	"context"

	"github.com/huynhanx03/go-common/pkg/i18n/gin"
	"github.com/huynhanx03/go-common/pkg/security/authentication"
	"github.com/huynhanx03/go-common/pkg/security/authorization"
	"github.com/huynhanx03/go-common/pkg/security/authorization/casbin"
	"github.com/huynhanx03/judgify/pkg/permissions"
)

// AdminAuthorizer maps go-common's per-domain actions to Judgify's global
// authorization rules. The domain remains the scoped resource ID.
func AdminAuthorizer(authorizer authorization.Authorizer) gin.Authorizer {
	return gin.AuthorizerFunc(func(ctx context.Context, domain, action string) error {
		principal, ok := authentication.FromContext(ctx)
		if !ok || !principal.Authenticated {
			return gin.ErrUnauthenticated
		}
		decision, err := authorizer.Authorize(ctx, authorization.Request{
			Principal:  principal,
			Scope:      casbin.SystemScope(),
			Resource:   permissions.ResourceKeyI18n,
			ResourceID: domain,
			Action:     action,
		})
		if err != nil {
			return err
		}
		if !decision.Allowed {
			return gin.ErrForbidden
		}
		return nil
	})
}
