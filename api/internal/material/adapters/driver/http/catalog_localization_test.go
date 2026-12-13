package http

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/i18n"
	contract "github.com/huynhanx03/judgify/internal/material/contract"
	"github.com/huynhanx03/judgify/internal/ports"
	problemContract "github.com/huynhanx03/judgify/internal/problem/contract"
	"github.com/stretchr/testify/require"
)

type materialTranslationCall struct {
	entity string
	key    string
}

type materialTranslationStub struct {
	calls []materialTranslationCall
	texts map[string]string
}

func (stub *materialTranslationStub) Translate(context.Context, string, i18n.Options) (i18n.Result, error) {
	return i18n.Result{}, i18n.ErrNotFound
}

func (stub *materialTranslationStub) TranslateSeed(_ context.Context, entity, key string, options i18n.Options) (i18n.Result, error) {
	stub.calls = append(stub.calls, materialTranslationCall{entity: entity, key: key})
	return i18n.Result{Text: stub.texts[key], Locale: options.Locale}, nil
}

type materialQueryStub struct {
	ports.MaterialQueryService
	response *contract.MaterialResponse
}

func (stub materialQueryStub) GetPublic(context.Context, uuid.UUID, bool) (*contract.MaterialResponse, error) {
	return stub.response, nil
}

func TestGetPublicLocalizesEmbeddedCatalogLabels(t *testing.T) {
	materialID := uuid.New()
	query := materialQueryStub{response: &contract.MaterialResponse{
		ID: materialID,
		Difficulty: &problemContract.DifficultyResult{
			Name: "difficulty.easy.name", Description: "difficulty.easy.description",
		},
		Tags: []*problemContract.TagResult{{
			Name:     "tag.array.name",
			Elements: []*problemContract.TagElementResult{{Name: "element.metal.name"}},
		}},
	}}
	translator := &materialTranslationStub{texts: map[string]string{
		"difficulty.easy.name":        "Easy",
		"difficulty.easy.description": "Basic",
		"tag.array.name":              "Array",
		"element.metal.name":          "Metal",
	}}

	response, err := NewMaterialHandler(nil, query, nil, translator).GetPublic(
		context.Background(), &materialIDRequest{ID: materialID.String()},
	)

	require.NoError(t, err)
	require.Equal(t, "Easy", response.Difficulty.Name)
	require.Equal(t, "Basic", response.Difficulty.Description)
	require.Equal(t, "Array", response.Tags[0].Name)
	require.Equal(t, "Metal", response.Tags[0].Elements[0].Name)
	require.Equal(t, []materialTranslationCall{
		{entity: "difficulty", key: "difficulty.easy.name"},
		{entity: "difficulty", key: "difficulty.easy.description"},
		{entity: "tag", key: "tag.array.name"},
		{entity: "element", key: "element.metal.name"},
	}, translator.calls)
}
