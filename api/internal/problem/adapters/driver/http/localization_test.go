package http

import (
	"context"
	"testing"

	"github.com/huynhanx03/go-common/pkg/i18n"
	"github.com/stretchr/testify/require"
)

type tagTranslationCall struct {
	entity string
	key    string
}

type tagTranslationStub struct {
	calls []tagTranslationCall
	texts map[string]string
}

func (stub *tagTranslationStub) Translate(context.Context, string, i18n.Options) (i18n.Result, error) {
	return i18n.Result{}, i18n.ErrNotFound
}

func (stub *tagTranslationStub) TranslateSeed(_ context.Context, domain, key string, options i18n.Options) (i18n.Result, error) {
	stub.calls = append(stub.calls, tagTranslationCall{entity: domain, key: key})
	return i18n.Result{Text: stub.texts[key], Locale: options.Locale}, nil
}

func TestLocalizeTagUsesKeysFromEachOwningDomain(t *testing.T) {
	translator := &tagTranslationStub{texts: map[string]string{
		"tag.array.name":     "Array",
		"element.metal.name": "Metal",
	}}
	response := &TagResponse{
		Name: "tag.array.name",
		Elements: []*TagElementResponse{{
			Name: "element.metal.name",
		}},
	}

	localizeTag(context.Background(), translator, response)

	require.Equal(t, "Array", response.Name)
	require.Equal(t, "Metal", response.Elements[0].Name)
	require.Equal(t, []tagTranslationCall{
		{entity: "tag", key: "tag.array.name"},
		{entity: "element", key: "element.metal.name"},
	}, translator.calls)
}
