package usecase

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	"github.com/huynhanx03/go-common/pkg/common/apperr"

	appcache "github.com/huynhanx03/judgify/internal/cache"
	dto "github.com/huynhanx03/judgify/internal/identity/contract"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/testutil"
	idMocks "github.com/huynhanx03/judgify/internal/testutil/mocks"
)

func newRoleTestEnv(t *testing.T) (
	*roleService,
	*idMocks.MockRoleRepository,
	*idMocks.MockAuthorizationService,
	testutil.TxManager,
) {
	t.Helper()
	ctrl := gomock.NewController(t)

	roleRepo := idMocks.NewMockRoleRepository(ctrl)
	authzSvc := idMocks.NewMockAuthorizationService(ctrl)
	txMgr := testutil.TxManager{}

	caches := appcache.New(testutil.NewCache())
	svc := NewRoleService(roleRepo, authzSvc, txMgr, caches.IdentityRole).(*roleService)
	return svc, roleRepo, authzSvc, txMgr
}

func TestFindAllRoles_Success(t *testing.T) {
	svc, roleRepo, _, _ := newRoleTestEnv(t)
	ctx := context.Background()

	// Fetch wraps the caller context with an OpenTelemetry span before invoking
	// the loader, so the repository receives a derived context.
	roleRepo.EXPECT().FindAll(gomock.Any()).Return([]*entity.Role{
		{ID: testutil.ID(1), Key: "admin", Name: "Admin", Type: entity.RoleTypeSystem},
		{ID: testutil.ID(2), Key: "student", Name: "Student", Type: entity.RoleTypeSystem},
	}, nil)

	roles, err := svc.FindAll(ctx)

	assert.NoError(t, err)
	assert.Len(t, roles, 2)
	assert.Equal(t, "admin", roles[0].Key)
	assert.Equal(t, "Student", roles[1].Name)
}

func TestGetRole_NotFound(t *testing.T) {
	svc, roleRepo, _, _ := newRoleTestEnv(t)
	ctx := context.Background()

	roleRepo.EXPECT().Get(gomock.Any(), testutil.ID(999)).Return(nil, apperr.New(apperr.CodeNotFound, "role not found", nil))

	role, err := svc.Get(ctx, testutil.ID(999))

	assert.Nil(t, role)
	assert.Error(t, err)
}

func TestSetRolePolicies_ReplacesCasbinPolicies(t *testing.T) {
	svc, roleRepo, authzSvc, _ := newRoleTestEnv(t)
	ctx := context.Background()
	rules := []dto.PolicyRule{{Resource: "problem", Action: "create"}}
	policySnapshot := &dto.RolePolicySnapshot{Revision: 2, Rules: rules}

	roleRepo.EXPECT().Get(ctx, testutil.ID(2)).Return(&entity.Role{ID: testutil.ID(2), Key: "teacher", Type: entity.RoleTypeSystem}, nil)
	authzSvc.EXPECT().SetRolePolicies(gomock.Any(), "teacher", int64(1), "Grant problem creation", rules).Return(policySnapshot, nil)

	resp, err := svc.SetPolicies(ctx, testutil.ID(2), &dto.RolePoliciesUpdateRequest{
		ExpectedRevision: 1,
		Reason:           "Grant problem creation",
		Rules:            rules,
	})

	assert.NoError(t, err)
	assert.Equal(t, policySnapshot, resp)
}
