package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/apperr"
	"github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/identity/attributevalue"
	dto "github.com/huynhanx03/judgify/internal/identity/contract"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	logging "github.com/huynhanx03/judgify/internal/platform/logging"
	"github.com/huynhanx03/judgify/internal/ports"
	"go.uber.org/zap"
)

func (s *userService) GetProfileAttributes(
	ctx context.Context,
	userID uuid.UUID,
) (*dto.ProfileAttributesResponse, error) {
	reader, _, err := s.profileAttributeValuePlane()
	if err != nil || ctx == nil || userID == uuid.Nil {
		if err != nil {
			return nil, err
		}
		return nil, apperr.New(apperr.CodeBadRequest, "invalid profile request", nil)
	}
	user, err := s.userRepo.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	attributes, err := reader.FindActiveProfileAttributes(ctx, userID)
	if err != nil {
		return nil, err
	}
	response, err := buildProfileAttributesResponse(user, attributes)
	if err != nil {
		return nil, err
	}
	logging.FromContext(ctx).Debug("self profile attributes loaded",
		zap.String("user_id", userID.String()),
		zap.Int("attribute_count", len(response.Attributes)))
	return response, nil
}

func (s *userService) UpdateProfileAttributes(
	ctx context.Context,
	userID uuid.UUID,
	req *dto.UpdateProfileAttributesRequest,
) (*dto.ProfileAttributesResponse, error) {
	reader, writer, err := s.profileAttributeValuePlane()
	if err != nil {
		return nil, err
	}
	if isNilTokenDependency(s.txMgr) {
		return nil, apperr.New(apperr.CodeInternalServer, "profile attribute mutation unavailable", nil)
	}
	if ctx == nil || userID == uuid.Nil || req == nil ||
		len(req.Mutations) == 0 || len(req.Mutations) > 256 {
		return nil, apperr.New(apperr.CodeBadRequest, "invalid profile attribute mutation", nil)
	}

	var response *dto.ProfileAttributesResponse
	err = s.txMgr.DoInTx(ctx, func(transactionContext context.Context) error {
		user, getErr := s.userRepo.Get(transactionContext, userID)
		if getErr != nil {
			return getErr
		}
		current, listErr := reader.FindActiveProfileAttributes(transactionContext, userID)
		if listErr != nil {
			return listErr
		}
		mutations, planErr := planSelfProfileAttributeMutations(userID, req.Mutations, current)
		if planErr != nil {
			return planErr
		}
		for _, mutation := range mutations {
			if _, writeErr := writer.ApplyActiveMutation(transactionContext, mutation); writeErr != nil {
				return mapSelfProfileAttributeMutationError(writeErr, mutation.DefinitionID)
			}
		}
		updated, listErr := reader.FindActiveProfileAttributes(transactionContext, userID)
		if listErr != nil {
			return listErr
		}
		response, listErr = buildProfileAttributesResponse(user, updated)
		return listErr
	})
	if err != nil {
		return nil, err
	}
	logging.FromContext(ctx).Info("self profile attributes updated",
		zap.String("user_id", userID.String()),
		zap.Int("mutation_count", len(req.Mutations)))
	return response, nil
}

func (s *userService) profileAttributeValuePlane() (
	ports.ActiveProfileAttributeValueReader,
	ports.UserAttributeValueWriter,
	error,
) {
	if s == nil || isNilTokenDependency(s.attrValueRepo) {
		return nil, nil, apperr.New(
			apperr.CodeInternalServer,
			"profile attribute value plane unavailable",
			ports.ErrUserAttributeValueWriterUnavailable,
		)
	}
	return s.attrValueRepo, s.attrValueRepo, nil
}

func planSelfProfileAttributeMutations(
	userID uuid.UUID,
	requested []dto.ProfileAttributeMutation,
	current []ports.ActiveProfileAttributeValue,
) ([]ports.UserAttributeValueMutation, error) {
	byDefinition := make(map[uuid.UUID]ports.ActiveProfileAttributeValue, len(current))
	willHaveValue := make(map[uuid.UUID]bool, len(current))
	for _, attribute := range current {
		if validateActiveProfileAttributeProjection(attribute) != nil {
			return nil, apperr.New(apperr.CodeInternalServer, "invalid profile schema projection", nil)
		}
		if _, duplicate := byDefinition[attribute.DefinitionID]; duplicate {
			return nil, apperr.New(apperr.CodeInternalServer, "invalid profile schema projection", nil)
		}
		byDefinition[attribute.DefinitionID] = attribute
		willHaveValue[attribute.DefinitionID] = attribute.HasValue
	}

	ordered := append([]dto.ProfileAttributeMutation(nil), requested...)
	sort.Slice(ordered, func(left, right int) bool {
		return bytes.Compare(ordered[left].DefinitionID[:], ordered[right].DefinitionID[:]) < 0
	})
	result := make([]ports.UserAttributeValueMutation, 0, len(ordered))
	var previous uuid.UUID
	for index, request := range ordered {
		if request.DefinitionID == uuid.Nil || request.ExpectedDefinitionVersion < 1 ||
			request.ExpectedValueVersion < 0 || request.Unset == (len(request.Value) > 0) {
			return nil, invalidSelfProfileAttributeMutation(request.DefinitionID)
		}
		if index > 0 && request.DefinitionID == previous {
			return nil, apperr.New(apperr.CodeBadRequest, "duplicate profile attribute mutation", nil).
				WithDetails(map[string]any{"reason": "duplicate_definition", "definition_id": request.DefinitionID.String()})
		}
		previous = request.DefinitionID
		attribute, exists := byDefinition[request.DefinitionID]
		if !exists || attribute.Visibility == entity.AttributeVisibilityAdmin ||
			attribute.DefinitionVersion != request.ExpectedDefinitionVersion {
			return nil, profileAttributeConflict(
				"profile schema changed; reload and try again", "profile_schema_changed",
				request.DefinitionID, ports.ErrUserAttributeDefinitionConflict)
		}
		if !attribute.UserEditable {
			return nil, profileAttributeConflict(
				"profile attribute is not user editable", "attribute_not_editable",
				request.DefinitionID, ports.ErrUserAttributeDefinitionConflict)
		}
		expectedValueVersion := int64(0)
		if attribute.HasValue {
			expectedValueVersion = attribute.ValueVersion
		}
		if request.ExpectedValueVersion != expectedValueVersion {
			return nil, profileAttributeConflict(
				"profile value changed; reload and try again", "profile_value_changed",
				request.DefinitionID, ports.ErrUserAttributeValueConflict)
		}
		mutation := ports.UserAttributeValueMutation{
			UserID:                    userID,
			DefinitionID:              request.DefinitionID,
			ExpectedDefinitionVersion: request.ExpectedDefinitionVersion,
			ExpectedValueVersion:      request.ExpectedValueVersion,
			Unset:                     request.Unset,
		}
		if !request.Unset {
			canonical, canonicalErr := attributevalue.Canonicalize(request.Value, profileAttributeDefinition(attribute))
			if canonicalErr != nil {
				return nil, apperr.New(apperr.CodeParamInvalid, "invalid profile attribute value", canonicalErr).
					WithDetails(map[string]any{"reason": "invalid_attribute_value", "definition_id": request.DefinitionID.String()})
			}
			mutation.Value = canonical
		}
		willHaveValue[request.DefinitionID] = !request.Unset
		result = append(result, mutation)
	}
	for _, attribute := range current {
		if attribute.Required && !willHaveValue[attribute.DefinitionID] {
			return nil, apperr.New(apperr.CodeParamInvalid, "required profile attribute value is missing", nil).
				WithDetails(map[string]any{"reason": "required_profile_value_missing", "definition_id": attribute.DefinitionID.String()})
		}
	}
	return result, nil
}

func buildProfileAttributesResponse(
	user *entity.User,
	attributes []ports.ActiveProfileAttributeValue,
) (*dto.ProfileAttributesResponse, error) {
	if user == nil || user.ID == uuid.Nil {
		return nil, apperr.New(apperr.CodeInternalServer, "invalid profile projection", nil)
	}
	response := &dto.ProfileAttributesResponse{
		Profile: dto.ProfileAttrs{
			ID: user.ID, Username: user.Username,
			JoinedAt: user.CreatedAt.UTC().Format(time.RFC3339),
		},
		Attributes: make([]dto.ProfileAttributeValueResponse, 0, len(attributes)),
	}
	for _, attribute := range attributes {
		if err := validateActiveProfileAttributeProjection(attribute); err != nil {
			return nil, apperr.New(apperr.CodeInternalServer, "invalid profile schema projection", err)
		}
		item := dto.ProfileAttributeValueResponse{
			DefinitionID:      attribute.DefinitionID,
			DefinitionVersion: attribute.DefinitionVersion,
			Kind:              attribute.Kind,
			Required:          attribute.Required,
			DataType:          string(attribute.DataType), Label: attribute.Label,
			Description: attribute.Description, Visibility: string(attribute.Visibility),
			UserEditable: attribute.UserEditable, DisplayOrder: attribute.DisplayOrder,
			Validation: append([]byte(nil), attribute.Validation...),
			HasValue:   attribute.HasValue, ValueVersion: attribute.ValueVersion,
		}
		if attribute.HasValue {
			canonical, err := attributevalue.Canonicalize(attribute.Value, profileAttributeDefinition(attribute))
			if err != nil || !bytes.Equal(canonical, attribute.Value) {
				return nil, apperr.New(apperr.CodeInternalServer, "invalid profile value projection", err)
			}
			item.Value = append(json.RawMessage(nil), canonical...)
			switch attribute.DefinitionID {
			case constant.AttributeIDFirstName:
				if err := json.Unmarshal(canonical, &response.Profile.FirstName); err != nil {
					return nil, apperr.New(apperr.CodeInternalServer, "invalid profile value projection", err)
				}
			case constant.AttributeIDLastName:
				if err := json.Unmarshal(canonical, &response.Profile.LastName); err != nil {
					return nil, apperr.New(apperr.CodeInternalServer, "invalid profile value projection", err)
				}
			case constant.AttributeIDGender:
				var gender int
				if err := json.Unmarshal(canonical, &gender); err != nil || gender < 0 || gender > 2 {
					if err == nil {
						err = errors.New("gender value is outside the supported range")
					}
					return nil, apperr.New(apperr.CodeInternalServer, "invalid fixed profile projection", err)
				}
				response.Profile.Gender = gender
			case constant.AttributeIDBirthday:
				if err := json.Unmarshal(canonical, &response.Profile.Birthday); err != nil {
					return nil, apperr.New(apperr.CodeInternalServer, "invalid profile value projection", err)
				}
			}
		}
		response.Attributes = append(response.Attributes, item)
	}
	sort.Slice(response.Attributes, func(left, right int) bool {
		if response.Attributes[left].DisplayOrder != response.Attributes[right].DisplayOrder {
			return response.Attributes[left].DisplayOrder < response.Attributes[right].DisplayOrder
		}
		return bytes.Compare(response.Attributes[left].DefinitionID[:], response.Attributes[right].DefinitionID[:]) < 0
	})
	return response, nil
}

func validateActiveProfileAttributeProjection(attribute ports.ActiveProfileAttributeValue) error {
	definition := profileAttributeDefinition(attribute)
	if definition.ID == uuid.Nil || attribute.DefinitionVersion < 1 ||
		(attribute.Kind != "system" && attribute.Kind != "custom") ||
		strings.TrimSpace(attribute.Label) != attribute.Label ||
		len(attribute.Label) < 2 || len(attribute.Label) > 128 ||
		len(attribute.Description) > 1024 || attribute.DisplayOrder < 0 || attribute.DisplayOrder > 10000 ||
		attribute.Visibility == entity.AttributeVisibilityAdmin ||
		(attribute.Required && !attribute.UserEditable) ||
		attributevalue.ValidateDefinition(definition) != nil {
		return errors.New("invalid active profile attribute definition")
	}
	if attribute.HasValue {
		if len(attribute.Value) == 0 || attribute.ValueVersion < 1 {
			return errors.New("invalid active profile attribute value")
		}
		return nil
	}
	if len(attribute.Value) != 0 || attribute.ValueVersion != 0 {
		return errors.New("inconsistent empty profile attribute value")
	}
	return nil
}

func profileAttributeDefinition(attribute ports.ActiveProfileAttributeValue) entity.AttributeDefinition {
	return entity.AttributeDefinition{
		ID:           attribute.DefinitionID,
		Kind:         attribute.Kind,
		Required:     attribute.Required,
		StatusID:     constant.AttributeStatusActiveID,
		Version:      attribute.DefinitionVersion,
		DataType:     attribute.DataType,
		Label:        attribute.Label,
		Description:  attribute.Description,
		Visibility:   attribute.Visibility,
		UserEditable: attribute.UserEditable,
		DisplayOrder: attribute.DisplayOrder,
		Validation:   append([]byte(nil), attribute.Validation...),
	}
}

func mapSelfProfileAttributeMutationError(err error, definitionID uuid.UUID) error {
	switch {
	case errors.Is(err, ports.ErrUserAttributeDefinitionConflict):
		return profileAttributeConflict("profile schema changed; reload and try again", "profile_schema_changed", definitionID, err)
	case errors.Is(err, ports.ErrUserAttributeValueConflict):
		return profileAttributeConflict("profile value changed; reload and try again", "profile_value_changed", definitionID, err)
	case errors.Is(err, attributevalue.ErrInvalidValue):
		return apperr.New(apperr.CodeParamInvalid, "invalid profile attribute value", err).
			WithDetails(map[string]any{"reason": "invalid_attribute_value", "definition_id": definitionID.String()})
	default:
		return err
	}
}

func invalidSelfProfileAttributeMutation(definitionID uuid.UUID) error {
	details := map[string]any{"reason": "invalid_attribute_mutation"}
	if definitionID != uuid.Nil {
		details["definition_id"] = definitionID.String()
	}
	return apperr.New(apperr.CodeBadRequest, "invalid profile attribute mutation", nil).WithDetails(details)
}

func profileAttributeConflict(message, reason string, definitionID uuid.UUID, cause error) error {
	return apperr.New(apperr.CodeConflict, message, cause).WithDetails(map[string]any{
		"reason": reason, "definition_id": definitionID.String(),
	})
}
