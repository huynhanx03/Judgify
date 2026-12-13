package usecase

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/apperr"
	"github.com/huynhanx03/go-common/pkg/common/tx"
	"github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/identity/attributevalue"
	dto "github.com/huynhanx03/judgify/internal/identity/contract"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	logging "github.com/huynhanx03/judgify/internal/platform/logging"
	"github.com/huynhanx03/judgify/internal/ports"
	"go.uber.org/zap"
)

const profileSchemaDigestDomain = "judgify/identity/profile-schema/v3"

type profileSchemaService struct {
	repository ports.ProfileSchemaRepository
	clock      func() time.Time
}

func (service *profileSchemaService) ResolveRequiredValues(
	ctx context.Context,
	userID uuid.UUID,
	evidence dto.ProfileSchemaEvidence,
) ([]ports.UserAttributeValueMutation, error) {
	if service == nil || isNilTokenDependency(service.repository) ||
		ctx == nil || ctx.Err() != nil || userID == uuid.Nil ||
		len(evidence.ProfileValues) == 0 || len(evidence.ProfileValues) > 128 {
		return nil, apperr.New(apperr.CodeBadRequest, "invalid profile schema evidence", ports.ErrProfileSchemaConflict)
	}
	definitions, err := service.repository.FindRequired(ctx)
	if err != nil {
		return nil, err
	}
	snapshot, err := projectProfileSchema(definitions, service.clock())
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(snapshot.Checksum, strings.TrimSpace(evidence.ProfileSchemaChecksum)) ||
		len(snapshot.Fields) != len(evidence.ProfileValues) {
		return nil, profileSchemaConflict()
	}
	byID := make(map[uuid.UUID]dto.ProfileValueInput, len(evidence.ProfileValues))
	for _, input := range evidence.ProfileValues {
		if input.DefinitionID == uuid.Nil || len(input.Value) == 0 ||
			len(input.Value) > attributevalue.MaxCanonicalBytes {
			return nil, apperr.New(apperr.CodeBadRequest, "invalid required profile value", ports.ErrProfileSchemaConflict)
		}
		if _, duplicate := byID[input.DefinitionID]; duplicate {
			return nil, apperr.New(apperr.CodeBadRequest, "duplicate required profile value", ports.ErrProfileSchemaConflict)
		}
		byID[input.DefinitionID] = input
	}

	mutations := make([]ports.UserAttributeValueMutation, 0, len(definitions))
	for _, definition := range definitions {
		input, exists := byID[definition.ID]
		if !exists {
			return nil, profileSchemaConflict()
		}
		canonical, canonicalErr := attributevalue.Canonicalize(input.Value, *definition)
		if canonicalErr != nil {
			return nil, apperr.New(apperr.CodeBadRequest, "required profile value does not match schema", canonicalErr).
				WithDetails(map[string]any{"definition_id": definition.ID.String(), "reason": "invalid_profile_value"})
		}
		mutations = append(mutations, ports.UserAttributeValueMutation{
			UserID: userID, DefinitionID: definition.ID,
			ExpectedDefinitionVersion: definition.Version,
			ExpectedValueVersion:      0,
			Value:                     append([]byte(nil), canonical...),
		})
	}
	sort.Slice(mutations, func(left, right int) bool {
		return bytes.Compare(mutations[left].DefinitionID[:], mutations[right].DefinitionID[:]) < 0
	})
	logging.FromContext(ctx).Debug(
		"required profile values resolved",
		zap.String("user_id", userID.String()),
		zap.Int("profile_attribute_count", len(mutations)),
	)
	return mutations, nil
}

func profileSchemaConflict() error {
	return apperr.New(
		apperr.CodeConflict,
		"profile schema changed; reload and try again",
		ports.ErrProfileSchemaConflict,
	).WithDetails(map[string]any{"reason": "profile_schema_changed"})
}

type profileSchemaFingerprintValue struct {
	Checksum string                         `json:"checksum"`
	Values   []profileSchemaFingerprintItem `json:"values"`
}

type profileSchemaFingerprintItem struct {
	DefinitionID uuid.UUID       `json:"definition_id"`
	Value        json.RawMessage `json:"value"`
}

func canonicalProfileSchemaEvidence(
	evidence dto.ProfileSchemaEvidence,
) (profileSchemaFingerprintValue, error) {
	if len(evidence.ProfileSchemaChecksum) != sha256.Size*2 ||
		len(evidence.ProfileValues) == 0 || len(evidence.ProfileValues) > 128 {
		return profileSchemaFingerprintValue{}, ports.ErrProfileSchemaConflict
	}
	checksum := strings.ToLower(strings.TrimSpace(evidence.ProfileSchemaChecksum))
	decoded, err := hex.DecodeString(checksum)
	if err != nil || len(decoded) != sha256.Size {
		return profileSchemaFingerprintValue{}, ports.ErrProfileSchemaConflict
	}
	items := make([]profileSchemaFingerprintItem, 0, len(evidence.ProfileValues))
	seen := make(map[uuid.UUID]struct{}, len(evidence.ProfileValues))
	for _, input := range evidence.ProfileValues {
		if input.DefinitionID == uuid.Nil {
			return profileSchemaFingerprintValue{}, ports.ErrProfileSchemaConflict
		}
		if _, duplicate := seen[input.DefinitionID]; duplicate {
			return profileSchemaFingerprintValue{}, ports.ErrProfileSchemaConflict
		}
		seen[input.DefinitionID] = struct{}{}
		value, err := canonicalProfileInputJSON(input.Value)
		if err != nil {
			return profileSchemaFingerprintValue{}, err
		}
		items = append(items, profileSchemaFingerprintItem{DefinitionID: input.DefinitionID, Value: value})
	}
	sort.Slice(items, func(left, right int) bool {
		return bytes.Compare(items[left].DefinitionID[:], items[right].DefinitionID[:]) < 0
	})
	return profileSchemaFingerprintValue{Checksum: checksum, Values: items}, nil
}

func canonicalProfileInputJSON(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || len(raw) > attributevalue.MaxCanonicalBytes {
		return nil, ports.ErrProfileSchemaConflict
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil || value == nil {
		return nil, ports.ErrProfileSchemaConflict
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, ports.ErrProfileSchemaConflict
	}
	switch value.(type) {
	case string, bool, json.Number:
	default:
		return nil, ports.ErrProfileSchemaConflict
	}
	canonical, err := json.Marshal(value)
	if err != nil || len(canonical) == 0 {
		return nil, ports.ErrProfileSchemaConflict
	}
	return canonical, nil
}

func NewProfileSchemaService(repository ports.ProfileSchemaRepository, _ tx.Manager) ports.ProfileSchemaService {
	return &profileSchemaService{
		repository: repository,
		clock:      func() time.Time { return time.Now().UTC() },
	}
}

func (service *profileSchemaService) GetOnboardingSchema(
	ctx context.Context,
) (*dto.ProfileSchemaResponse, error) {
	if service == nil || isNilTokenDependency(service.repository) || ctx == nil || ctx.Err() != nil {
		return nil, apperr.New(apperr.CodeInternalServer, "profile schema unavailable", ports.ErrProfileSchemaUnavailable)
	}
	definitions, err := service.repository.FindRequired(ctx)
	if err != nil {
		return nil, err
	}
	response, err := projectProfileSchema(definitions, service.clock())
	if err != nil {
		return nil, err
	}
	logging.FromContext(ctx).Debug(
		"onboarding profile schema loaded",
		zap.Int("profile_attribute_count", len(response.Fields)),
	)
	return response, nil
}

func projectProfileSchema(
	definitions []*entity.AttributeDefinition,
	now time.Time,
) (*dto.ProfileSchemaResponse, error) {
	if len(definitions) == 0 || len(definitions) > 128 || now.IsZero() {
		return nil, ports.ErrProfileSchemaUnavailable
	}
	fields := make([]dto.ProfileSchemaField, 0, len(definitions))
	definitionIDs := make(map[uuid.UUID]struct{}, len(definitions))
	for _, definition := range definitions {
		if definition == nil || definition.ID == uuid.Nil ||
			(definition.Kind != "system" && definition.Kind != "custom") ||
			definition.StatusID != constant.AttributeStatusActiveID || !definition.Required ||
			definition.Version < 1 || definition.Visibility == entity.AttributeVisibilityAdmin ||
			!definition.UserEditable || attributevalue.ValidateDefinition(*definition) != nil {
			return nil, ports.ErrProfileSchemaUnavailable
		}
		if _, duplicate := definitionIDs[definition.ID]; duplicate {
			return nil, ports.ErrProfileSchemaUnavailable
		}
		definitionIDs[definition.ID] = struct{}{}
		fields = append(fields, dto.ProfileSchemaField{
			DefinitionID: definition.ID,
			DataType:     string(definition.DataType),
			Label:        definition.Label,
			Description:  definition.Description,
			Visibility:   string(definition.Visibility),
			UserEditable: definition.UserEditable,
			DisplayOrder: definition.DisplayOrder,
			Validation:   append([]byte(nil), definition.Validation...),
		})
	}
	sort.Slice(fields, func(left, right int) bool {
		if fields[left].DisplayOrder != fields[right].DisplayOrder {
			return fields[left].DisplayOrder < fields[right].DisplayOrder
		}
		return bytes.Compare(fields[left].DefinitionID[:], fields[right].DefinitionID[:]) < 0
	})
	payload, err := json.Marshal(fields)
	if err != nil || len(payload) == 0 || len(payload) > 1<<20 {
		return nil, ports.ErrProfileSchemaUnavailable
	}
	framed := append(append([]byte(profileSchemaDigestDomain), 0), payload...)
	digest := sha256.Sum256(framed)
	return &dto.ProfileSchemaResponse{
		Checksum:   hex.EncodeToString(digest[:]),
		Fields:     fields,
		ServerTime: now.UTC(),
	}, nil
}
