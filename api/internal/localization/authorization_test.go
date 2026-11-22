package localization

import (
	"context"
	"errors"
	"testing"
	"time"

	i18ngin "github.com/huynhanx03/go-common/pkg/i18n/gin"
	"github.com/huynhanx03/go-common/pkg/security/authentication"
	"github.com/huynhanx03/go-common/pkg/security/authorization"
	"github.com/huynhanx03/go-common/pkg/security/authorization/casbin"
	"github.com/huynhanx03/judgify/pkg/permissions"
)

func TestAdminAuthorizerScopesEachActionToTheRequestedDomain(t *testing.T) {
	authorizer := &authorizationRecorder{decision: authorization.Decision{Allowed: true}}
	principal := authentication.Principal{
		Authenticated: true, Subject: "admin", AuthenticatedUntil: time.Now().Add(time.Hour),
	}
	ctx := authentication.WithPrincipal(context.Background(), principal)

	if err := AdminAuthorizer(authorizer).Authorize(ctx, ProblemDomain, "translation:write"); err != nil {
		t.Fatalf("Authorize() error = %v", err)
	}
	if authorizer.calls != 1 {
		t.Fatalf("authorization calls = %d, want 1", authorizer.calls)
	}
	want := authorization.Request{
		Principal:  principal,
		Scope:      casbin.SystemScope(),
		Resource:   permissions.ResourceKeyI18n,
		ResourceID: ProblemDomain,
		Action:     "translation:write",
	}
	if authorizer.request != want {
		t.Fatalf("authorization request = %+v, want %+v", authorizer.request, want)
	}
}

func TestAdminAuthorizerRejectsAnonymousAndDeniedRequests(t *testing.T) {
	authorizer := &authorizationRecorder{decision: authorization.Decision{Allowed: false}}
	check := AdminAuthorizer(authorizer)

	if err := check.Authorize(context.Background(), ProblemDomain, "domain:read"); !errors.Is(err, i18ngin.ErrUnauthenticated) {
		t.Fatalf("anonymous authorization error = %v, want unauthenticated", err)
	}
	if authorizer.calls != 0 {
		t.Fatalf("authorizer called %d times for anonymous request, want 0", authorizer.calls)
	}

	principal := authentication.Principal{
		Authenticated: true, Subject: "admin", AuthenticatedUntil: time.Now().Add(time.Hour),
	}
	ctx := authentication.WithPrincipal(context.Background(), principal)
	if err := check.Authorize(ctx, CultivationDomain, "translation:write"); !errors.Is(err, i18ngin.ErrForbidden) {
		t.Fatalf("denied authorization error = %v, want forbidden", err)
	}
	if authorizer.request.ResourceID != CultivationDomain {
		t.Fatalf("denied request domain = %q, want %q", authorizer.request.ResourceID, CultivationDomain)
	}
}

type authorizationRecorder struct {
	decision authorization.Decision
	request  authorization.Request
	calls    int
}

func (recorder *authorizationRecorder) Authorize(_ context.Context, request authorization.Request) (authorization.Decision, error) {
	recorder.calls++
	recorder.request = request
	return recorder.decision, nil
}
