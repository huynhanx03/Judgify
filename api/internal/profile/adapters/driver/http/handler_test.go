package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/apperr"
	"github.com/huynhanx03/go-common/pkg/i18n"
	i18ngin "github.com/huynhanx03/go-common/pkg/i18n/gin"
	"github.com/huynhanx03/go-common/pkg/security/authentication"
	"github.com/stretchr/testify/require"

	identitydto "github.com/huynhanx03/judgify/internal/identity/contract"
)

type profileReaderFunc func(context.Context, uuid.UUID) (*identitydto.ProfileResponse, error)

func (read profileReaderFunc) Get(
	ctx context.Context,
	userID uuid.UUID,
) (*identitydto.ProfileResponse, error) {
	return read(ctx, userID)
}

func TestHandlerReturnsCompatibleAuthenticatedProfileEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.New()
	handler, err := NewHandler(profileReaderFunc(func(
		_ context.Context,
		requested uuid.UUID,
	) (*identitydto.ProfileResponse, error) {
		require.Equal(t, userID, requested)
		return &identitydto.ProfileResponse{ID: userID, Username: "judge-user"}, nil
	}))
	require.NoError(t, err)
	router := gin.New()
	router.GET("/users/profile", handler.GetProfile)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/users/profile", nil)
	request = request.WithContext(authentication.WithPrincipal(request.Context(), validPrincipal(userID)))

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	var body struct {
		Code int `json:"code"`
		Data struct {
			ID       uuid.UUID `json:"id"`
			Username string    `json:"username"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(recorder.Body).Decode(&body))
	require.Equal(t, apperr.CodeSuccess, body.Code)
	require.Equal(t, userID, body.Data.ID)
	require.Equal(t, "judge-user", body.Data.Username)
}

func TestHandlerRejectsMissingPrincipalBeforeReadingProfile(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var calls atomic.Int64
	handler, err := NewHandler(profileReaderFunc(func(
		context.Context,
		uuid.UUID,
	) (*identitydto.ProfileResponse, error) {
		calls.Add(1)
		return nil, nil
	}))
	require.NoError(t, err)
	router := gin.New()
	router.GET("/users/profile", handler.GetProfile)
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/users/profile", nil))

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
	require.Zero(t, calls.Load())
}

func validPrincipal(userID uuid.UUID) authentication.Principal {
	now := time.Now().UTC()
	return authentication.Principal{
		Authenticated:      true,
		Subject:            userID.String(),
		UserID:             userID.String(),
		SessionID:          uuid.NewString(),
		TokenID:            uuid.NewString(),
		AuthenticatedAt:    now.Add(-time.Minute),
		AuthenticatedUntil: now.Add(time.Hour),
		SecurityVersion:    1,
	}
}

type profileTranslationCall struct {
	entity string
	key    string
	locale string
}

type profileTranslationStub struct {
	calls []profileTranslationCall
	texts map[string]string
}

func (stub *profileTranslationStub) Translate(context.Context, string, i18n.Options) (i18n.Result, error) {
	return i18n.Result{}, i18n.ErrNotFound
}

func (stub *profileTranslationStub) TranslateSeed(_ context.Context, entity, key string, options i18n.Options) (i18n.Result, error) {
	stub.calls = append(stub.calls, profileTranslationCall{entity: entity, key: key, locale: options.Locale})
	return i18n.Result{Text: stub.texts[key], Locale: options.Locale}, nil
}

func TestHandlerLocalizesSeededLabelsInProfileResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.New()
	profile := &identitydto.ProfileResponse{
		ID: userID,
		Cultivation: &identitydto.CultivationInfo{
			Level: identitydto.LevelInfo{Name: "level.mortal.name"},
			Rank:  identitydto.RankInfo{Name: "rank.qi_refining.name"},
			RootBone: &identitydto.TraitInfo{
				Name: "trait.local_root_bone.name", Description: "trait.local_root_bone.description",
				RarityName: "rarity.common.name",
			},
		},
		ProblemStats: &identitydto.ProblemStats{
			ByDifficulty: []identitydto.DiffStat{{Name: "difficulty.easy.name"}},
			ByTag: []identitydto.TagStat{{
				Name:     "tag.array.name",
				Elements: []identitydto.ElementBrief{{Code: "metal", Name: "element.metal.name"}},
			}},
		},
	}
	translator := &profileTranslationStub{texts: map[string]string{
		"level.mortal.name": "Mortal", "rank.qi_refining.name": "Qi Refining",
		"trait.local_root_bone.name": "Spirit Root", "trait.local_root_bone.description": "A foundation trait.",
		"rarity.common.name": "Common", "difficulty.easy.name": "Easy",
		"tag.array.name": "Array", "element.metal.name": "Metal",
	}}
	handler, err := NewHandler(profileReaderFunc(func(context.Context, uuid.UUID) (*identitydto.ProfileResponse, error) {
		return profile, nil
	}), translator)
	require.NoError(t, err)
	router := gin.New()
	middleware, err := i18ngin.NewLocaleMiddleware(i18ngin.LocaleConfig{
		DefaultLocale: "vi", SupportedLocales: []string{"vi", "en"},
	})
	require.NoError(t, err)
	router.Use(middleware)
	router.GET("/users/profile", handler.GetProfile)
	request := httptest.NewRequest(http.MethodGet, "/users/profile", nil)
	request.Header.Set("Accept-Language", "en")
	request = request.WithContext(authentication.WithPrincipal(request.Context(), validPrincipal(userID)))
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	for _, value := range []string{"Mortal", "Qi Refining", "Spirit Root", "A foundation trait.", "Common", "Easy", "Array", "Metal"} {
		require.Contains(t, recorder.Body.String(), value)
	}
	require.Len(t, translator.calls, 8)
	for _, call := range translator.calls {
		require.Equal(t, "en", call.locale)
	}
}
