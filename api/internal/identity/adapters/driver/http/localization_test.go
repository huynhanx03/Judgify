package http

import (
	"context"
	"testing"

	"github.com/huynhanx03/go-common/pkg/i18n"
	cultivationcontract "github.com/huynhanx03/judgify/internal/cultivation/contract"
	"github.com/stretchr/testify/require"
)

type offerTranslationCall struct {
	entity string
	key    string
}

type offerTranslationStub struct {
	calls []offerTranslationCall
	texts map[string]string
}

func (stub *offerTranslationStub) Translate(context.Context, string, i18n.Options) (i18n.Result, error) {
	return i18n.Result{}, i18n.ErrNotFound
}

func (stub *offerTranslationStub) TranslateSeed(_ context.Context, entity, key string, options i18n.Options) (i18n.Result, error) {
	stub.calls = append(stub.calls, offerTranslationCall{entity: entity, key: key})
	return i18n.Result{Text: stub.texts[key], Locale: options.Locale}, nil
}

func TestLocalizeTraitOfferUsesTraitAndRarityKeys(t *testing.T) {
	translator := &offerTranslationStub{texts: map[string]string{
		"trait.local_root_bone.name": "Spirit Root",
		"trait.local_talent_1.name":  "Quick Study",
		"rarity.common.name":         "Common",
	}}
	offer := &cultivationcontract.TraitOfferResponse{
		RootBone: &cultivationcontract.TraitOfferTraitResponse{
			Name: "trait.local_root_bone.name", RarityName: "rarity.common.name",
		},
		Talents: []*cultivationcontract.TraitOfferTraitResponse{{
			Name: "trait.local_talent_1.name", RarityName: "rarity.common.name",
		}},
	}

	localizeTraitOffer(context.Background(), translator, offer)

	require.Equal(t, "Spirit Root", offer.RootBone.Name)
	require.Equal(t, "Quick Study", offer.Talents[0].Name)
	require.Equal(t, "Common", offer.Talents[0].RarityName)
	require.Equal(t, []offerTranslationCall{
		{entity: "trait", key: "trait.local_root_bone.name"},
		{entity: "rarity", key: "rarity.common.name"},
		{entity: "trait", key: "trait.local_talent_1.name"},
		{entity: "rarity", key: "rarity.common.name"},
	}, translator.calls)
}
