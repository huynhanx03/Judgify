package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	commonhandler "github.com/huynhanx03/go-common/pkg/common/http/handler"
	"github.com/huynhanx03/go-common/pkg/i18n"
	i18ngin "github.com/huynhanx03/go-common/pkg/i18n/gin"
	"github.com/huynhanx03/judgify/internal/cultivation/contract"
	"github.com/huynhanx03/judgify/internal/testutil/mocks"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

type translationCall struct {
	entity string
	key    string
	locale string
}

type translationStub struct {
	calls *[]translationCall
	texts map[string]string
}

func (stub translationStub) Translate(_ context.Context, key string, options i18n.Options) (i18n.Result, error) {
	return i18n.Result{Text: stub.texts[key], Locale: options.Locale}, nil
}

func (stub translationStub) TranslateSeed(ctx context.Context, entity, key string, options i18n.Options) (i18n.Result, error) {
	if stub.calls != nil {
		*stub.calls = append(*stub.calls, translationCall{entity: entity, key: key, locale: options.Locale})
	}
	return stub.Translate(ctx, key, options)
}

func TestPublicElementListUsesRequestedTranslation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	controller := gomock.NewController(t)
	service := mocks.NewMockElementService(controller)
	elementID := uuid.MustParse("019c1234-abcd-7005-8000-000000000001")
	service.EXPECT().FindAll(gomock.Any()).Return([]*contract.ElementResponse{{
		ID: elementID, Name: "element.metal.name", Description: "element.metal.description", Code: "metal",
	}}, nil)
	calls := make([]translationCall, 0, 2)
	translator := translationStub{calls: &calls, texts: map[string]string{
		"element.metal.name":        "Metal",
		"element.metal.description": "A metal element",
	}}

	router := gin.New()
	middleware, err := i18ngin.NewLocaleMiddleware(i18ngin.LocaleConfig{
		DefaultLocale: "vi", SupportedLocales: []string{"vi", "en"},
	})
	require.NoError(t, err)
	router.Use(middleware)
	router.GET("/elements", commonhandler.WrapNoReq(NewElementHandler(service, translator).FindAll))
	request := httptest.NewRequest(http.MethodGet, "/elements", nil)
	request.Header.Set("Accept-Language", "en")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), `"name":"Metal"`)
	require.Contains(t, response.Body.String(), `"description":"A metal element"`)
	require.Equal(t, []translationCall{
		{entity: "element", key: "element.metal.name", locale: "en"},
		{entity: "element", key: "element.metal.description", locale: "en"},
	}, calls)
}
