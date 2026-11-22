package localization

import (
	"context"
	"errors"
	"testing"

	"github.com/huynhanx03/go-common/pkg/i18n"
)

func TestSeedTranslationRoutesByOwningDomainAndKeepsSourceFallback(t *testing.T) {
	cultivation := &seedTestClient{result: i18n.Result{Text: "Metal", Locale: "en"}}
	problem := &seedTestClient{result: i18n.Result{Text: "Algorithm", Locale: "en"}}
	translator := seedTranslator{cultivation: cultivation, problem: problem}

	if got := LocalizeSeed(context.Background(), translator, "element", "element.metal.name"); got != "Metal" {
		t.Fatalf("element translation = %q, want Metal", got)
	}
	if got := LocalizeSeed(context.Background(), translator, "tag", "tag.array.name"); got != "Algorithm" {
		t.Fatalf("tag translation = %q, want Algorithm", got)
	}
	if cultivation.key != "element.metal.name" || problem.key != "tag.array.name" {
		t.Fatalf("translation keys = cultivation %q, problem %q", cultivation.key, problem.key)
	}
	if cultivation.calls != 1 || problem.calls != 1 {
		t.Fatalf("translation clients called cultivation=%d problem=%d, want once each", cultivation.calls, problem.calls)
	}
	if cultivation.locale != DefaultLocale {
		t.Fatalf("default locale = %q, want %q", cultivation.locale, DefaultLocale)
	}

	englishContext := i18n.WithLocale(context.Background(), "en")
	if got := LocalizeSeed(englishContext, translator, "tag", "tag.array.name"); got != "Algorithm" {
		t.Fatalf("English tag translation = %q, want Algorithm", got)
	}
	if problem.locale != "en" {
		t.Fatalf("request locale = %q, want en", problem.locale)
	}

	problem.err = i18n.ErrNotFound
	if got := LocalizeSeed(context.Background(), translator, "tag", "tag.array.name"); got != "tag.array.name" {
		t.Fatalf("missing translation fallback = %q, want stored key", got)
	}
	problem.err = nil
	problem.result = i18n.Result{}
	if got := LocalizeSeed(context.Background(), translator, "tag", "tag.array.name"); got != "tag.array.name" {
		t.Fatalf("empty translation fallback = %q, want stored key", got)
	}
	if got := LocalizeSeed(context.Background(), translator, "unknown", "unknown.key"); got != "unknown.key" {
		t.Fatalf("unknown entity fallback = %q, want stored key", got)
	}
	if got := LocalizeSeed(context.Background(), nil, "tag", "tag.array.name"); got != "tag.array.name" {
		t.Fatalf("missing translator fallback = %q, want stored key", got)
	}
	callsBeforeCustomText := problem.calls
	if got := LocalizeSeed(context.Background(), translator, "tag", "Custom tag"); got != "Custom tag" {
		t.Fatalf("custom catalog text fallback = %q, want source text", got)
	}
	if problem.calls != callsBeforeCustomText {
		t.Fatalf("custom text reached translator %d times, want no additional lookup", problem.calls-callsBeforeCustomText)
	}
}

type seedTestClient struct {
	result i18n.Result
	err    error
	key    string
	locale string
	calls  int
}

func (client *seedTestClient) Translate(_ context.Context, key string, options i18n.Options) (i18n.Result, error) {
	client.calls++
	client.key = key
	client.locale = options.Locale
	return client.result, client.err
}

func TestSeedTranslatorRejectsUnknownEntity(t *testing.T) {
	translator := seedTranslator{}
	_, err := translator.TranslateSeed(context.Background(), "unknown", "unknown.key", i18n.Options{})
	if !errors.Is(err, i18n.ErrInvalidDefinition) {
		t.Fatalf("unknown entity error = %v, want invalid definition", err)
	}
}
