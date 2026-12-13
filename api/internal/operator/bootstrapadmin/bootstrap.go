package bootstrapadmin

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
	commoncasbin "github.com/huynhanx03/go-common/pkg/security/authorization/casbin"
	commonpassword "github.com/huynhanx03/go-common/pkg/security/password"
	"github.com/huynhanx03/judgify/internal/platform/correlation"

	identityconstant "github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/attributedefinition"
	"github.com/huynhanx03/judgify/internal/ent/generate/role"
	identitydomain "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	tenantdb "github.com/huynhanx03/judgify/internal/tenant/adapters/driven/db"
	tenantdomain "github.com/huynhanx03/judgify/internal/tenant/domain"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

const (
	protectedRoleKey       = identityconstant.ProtectedSuperadminRoleKey
	defaultStudentRoleKey  = identityconstant.DefaultUserRoleKey
	authorizationStateID   = "default"
	authorizationRevision  = int64(1)
	passwordCredentialType = "password"
	passwordHashKey        = "hash"
)

var ErrAlreadyInitialized = errors.New("bootstrap-admin: database is already initialized or inconsistent")

// Bootstrap creates the only initial privileged account in a fresh,
// migration-owned database. It never repairs, overwrites, or merges state:
// any existing authorization data causes the whole transaction to roll back.
func Bootstrap(ctx context.Context, client *generate.Client, input Input) (uuid.UUID, error) {
	defer input.Clear()
	if client == nil || ctx == nil || !validUsername(input.Username) || !validPassword(input.Password) {
		return uuid.Nil, ErrInvalidInput
	}

	passwordHasher, err := commonpassword.New(commonpassword.DefaultPassword())
	if err != nil {
		return uuid.Nil, fmt.Errorf("bootstrap-admin: configure password hasher: %w", err)
	}
	passwordHash, err := passwordHasher.Hash(ctx, input.Password)
	if err != nil {
		return uuid.Nil, fmt.Errorf("bootstrap-admin: hash password: %w", err)
	}

	ctx = correlation.EnsureContext(ctx)
	communityScope, err := tenantctx.Tenant(tenantdomain.CommunityID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("bootstrap-admin: create Community tenant scope: %w", err)
	}
	ctx = tenantctx.WithContext(ctx, communityScope)
	var administratorID uuid.UUID
	err = platformtx.NewEntUnitOfWork(client).Within(ctx, func(txCtx context.Context) error {
		txClient, txErr := platformtx.Client(txCtx, nil)
		if txErr != nil {
			return txErr
		}
		state, stateErr := readDatabaseState(commonent.SkipSoftDelete(txCtx), txClient)
		if stateErr != nil {
			return stateErr
		}
		if stateErr = validateFreshState(state); stateErr != nil {
			return stateErr
		}

		if len(state.roles) == 0 {
			if createErr := createStudentRole(txCtx, txClient); createErr != nil {
				return createErr
			}
		}
		if createErr := createProtectedRole(txCtx, txClient); createErr != nil {
			return createErr
		}
		if createErr := createRequiredSystemAttributes(txCtx, txClient); createErr != nil {
			return createErr
		}
		var createErr error
		administratorID, createErr = uuid.NewV7()
		if createErr != nil {
			return fmt.Errorf("bootstrap-admin: allocate administrator ID: %w", createErr)
		}
		if createErr = txClient.User.Create().
			SetID(administratorID).
			SetUsername(input.Username).
			SetStatusID(identitydomain.UserStatusActiveID).
			SetSecurityVersion(1).
			Exec(txCtx); createErr != nil {
			return fmt.Errorf("bootstrap-admin: create administrator: %w", createErr)
		}
		if createErr = txClient.Credential.Create().
			SetUserID(administratorID).
			SetType(passwordCredentialType).
			SetCredentialData(map[string]any{passwordHashKey: passwordHash}).
			SetVersion(1).
			SetActive(true).
			Exec(txCtx); createErr != nil {
			return fmt.Errorf("bootstrap-admin: create password credential: %w", createErr)
		}
		if createErr = tenantdb.BootstrapCommunity(txCtx, txClient, administratorID); createErr != nil {
			return fmt.Errorf("bootstrap-admin: initialize Judgify Community: %w", createErr)
		}

		if createErr = txClient.CasbinRule.Create().
			SetPtype("g").
			SetV0("user:" + administratorID.String()).
			SetV1("role:" + protectedRoleKey).
			SetV2(commoncasbin.SystemScope().Key()).
			Exec(txCtx); createErr != nil {
			return fmt.Errorf("bootstrap-admin: assign administrator role: %w", createErr)
		}
		if createErr = txClient.CasbinRule.Create().
			SetPtype("p").
			SetV0("role:" + protectedRoleKey).
			SetV1("*").
			SetV2("*").
			SetV3("*").
			Exec(txCtx); createErr != nil {
			return fmt.Errorf("bootstrap-admin: create administrator policy: %w", createErr)
		}
		if createErr = txClient.AuthorizationState.Create().
			SetID(authorizationStateID).
			SetDesiredRevision(authorizationRevision).
			SetUpdatedBy(administratorID).
			Exec(txCtx); createErr != nil {
			return fmt.Errorf("bootstrap-admin: create authorization state: %w", createErr)
		}

		_, createErr = audit.NewRepository().Append(txCtx, audit.Entry{
			ActorUserID: &administratorID,
			Action:      "bootstrap_admin.initialize",
			Resource:    "authorization",
			ResourceID:  authorizationStateID,
			Reason:      "initial production administrator bootstrap",
			Before:      map[string]any{},
			After: map[string]any{
				"administrator_user_id":  administratorID.String(),
				"authorization_revision": authorizationRevision,
				"roles":                  []string{protectedRoleKey, defaultStudentRoleKey},
				"system_attribute_ids":   systemAttributeIDs(),
			},
		})
		if createErr != nil {
			return fmt.Errorf("bootstrap-admin: append audit record: %w", createErr)
		}
		return nil
	})
	if err != nil {
		return uuid.Nil, err
	}
	return administratorID, nil
}

func createRequiredSystemAttributes(ctx context.Context, client *generate.Client) error {
	for _, spec := range identityconstant.RequiredSystemAttributeCatalog() {
		if err := client.AttributeDefinition.Create().
			SetID(spec.ID).
			SetKind(attributedefinition.KindSystem).
			SetRequired(true).
			SetStatusID(identityconstant.AttributeStatusActiveID).
			SetVersion(1).
			SetDataType(attributedefinition.DataType(spec.DataType)).
			SetLabel(spec.Label).
			SetDescription(spec.Description).
			SetVisibility(attributedefinition.VisibilityPrivate).
			SetUserEditable(true).
			SetDisplayOrder(spec.DisplayOrder).
			SetValidation([]byte(spec.Validation)).
			Exec(ctx); err != nil {
			return fmt.Errorf("bootstrap-admin: create system attribute %s: %w", spec.ID, err)
		}
	}
	return nil
}

func systemAttributeIDs() []string {
	catalog := identityconstant.RequiredSystemAttributeCatalog()
	keys := make([]string, len(catalog))
	for index, spec := range catalog {
		keys[index] = spec.ID.String()
	}
	return keys
}

type databaseState struct {
	authorizationStates  int
	users                int
	credentials          int
	casbinRules          int
	audits               int
	attributeDefinitions int
	attributeValues      int
	roles                []roleState
}

type roleState struct {
	key     string
	typeID  int8
	active  bool
	version int64
	deleted bool
}

func readDatabaseState(ctx context.Context, client *generate.Client) (databaseState, error) {
	if client == nil {
		return databaseState{}, ErrInvalidInput
	}
	state := databaseState{}
	var err error
	if state.authorizationStates, err = client.AuthorizationState.Query().Count(ctx); err != nil {
		return databaseState{}, fmt.Errorf("bootstrap-admin: inspect authorization state: %w", err)
	}
	if state.authorizationStates != 0 {
		return databaseState{}, ErrAlreadyInitialized
	}
	if state.users, err = client.User.Query().Count(ctx); err != nil {
		return databaseState{}, fmt.Errorf("bootstrap-admin: inspect users: %w", err)
	}
	if state.users != 0 {
		return databaseState{}, ErrAlreadyInitialized
	}
	if state.credentials, err = client.Credential.Query().Count(ctx); err != nil {
		return databaseState{}, fmt.Errorf("bootstrap-admin: inspect credentials: %w", err)
	}
	if state.credentials != 0 {
		return databaseState{}, ErrAlreadyInitialized
	}
	if state.casbinRules, err = client.CasbinRule.Query().Count(ctx); err != nil {
		return databaseState{}, fmt.Errorf("bootstrap-admin: inspect authorization policies: %w", err)
	}
	if state.casbinRules != 0 {
		return databaseState{}, ErrAlreadyInitialized
	}
	if state.audits, err = client.AuditLog.Query().Count(ctx); err != nil {
		return databaseState{}, fmt.Errorf("bootstrap-admin: inspect audit records: %w", err)
	}
	if state.audits != 0 {
		return databaseState{}, ErrAlreadyInitialized
	}
	if state.attributeDefinitions, err = client.AttributeDefinition.Query().Count(ctx); err != nil {
		return databaseState{}, fmt.Errorf("bootstrap-admin: inspect attribute definitions: %w", err)
	}
	if state.attributeDefinitions != 0 {
		return databaseState{}, ErrAlreadyInitialized
	}
	if state.attributeValues, err = client.UserAttributeValue.Query().Count(ctx); err != nil {
		return databaseState{}, fmt.Errorf("bootstrap-admin: inspect attribute values: %w", err)
	}
	if state.attributeValues != 0 {
		return databaseState{}, ErrAlreadyInitialized
	}
	records, err := client.Role.Query().Where(role.TypeEQ(int8(identitydomain.RoleTypeSystem))).All(ctx)
	if err != nil {
		return databaseState{}, fmt.Errorf("bootstrap-admin: inspect roles: %w", err)
	}
	state.roles = make([]roleState, 0, len(records))
	for _, record := range records {
		if record == nil {
			return databaseState{}, ErrAlreadyInitialized
		}
		state.roles = append(state.roles, roleState{
			key:     record.Key,
			typeID:  record.Type,
			active:  record.Status == role.StatusActive,
			version: record.Version,
			deleted: record.DeletedAt != nil,
		})
	}
	return state, nil
}

func validateFreshState(state databaseState) error {
	if state.authorizationStates != 0 || state.users != 0 || state.credentials != 0 ||
		state.casbinRules != 0 || state.audits != 0 ||
		state.attributeDefinitions != 0 || state.attributeValues != 0 {
		return ErrAlreadyInitialized
	}
	if len(state.roles) == 0 {
		return nil
	}
	if len(state.roles) != 1 {
		return ErrAlreadyInitialized
	}
	student := state.roles[0]
	if student.key != defaultStudentRoleKey || student.typeID != int8(identitydomain.RoleTypeSystem) || !student.active || student.version != 1 || student.deleted {
		return ErrAlreadyInitialized
	}
	return nil
}

func createStudentRole(ctx context.Context, client *generate.Client) error {
	if err := client.Role.Create().
		SetType(int8(identitydomain.RoleTypeSystem)).
		SetKey(defaultStudentRoleKey).
		SetName("Student").
		SetDescription("Default learner role").
		SetStatus(role.StatusActive).
		SetVersion(1).
		Exec(ctx); err != nil {
		return fmt.Errorf("bootstrap-admin: create default student role: %w", err)
	}
	return nil
}

func createProtectedRole(ctx context.Context, client *generate.Client) error {
	if err := client.Role.Create().
		SetType(int8(identitydomain.RoleTypeSystem)).
		SetKey(protectedRoleKey).
		SetName("Super Administrator").
		SetDescription("Protected break-glass administrator role").
		SetStatus(role.StatusActive).
		SetVersion(1).
		Exec(ctx); err != nil {
		return fmt.Errorf("bootstrap-admin: create protected administrator role: %w", err)
	}
	return nil
}
