package http

import (
	"context"
	"errors"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/apperr"
	"github.com/huynhanx03/go-common/pkg/common/http/response"

	"github.com/huynhanx03/judgify/internal/authctx"
	identityhttp "github.com/huynhanx03/judgify/internal/identity/adapters/driver/http"
	identitydto "github.com/huynhanx03/judgify/internal/identity/contract"
	"github.com/huynhanx03/judgify/internal/localization"
)

var ErrInvalidProfileHandler = errors.New("profile http: invalid handler")

type Reader interface {
	Get(context.Context, uuid.UUID) (*identitydto.ProfileResponse, error)
}

type Handler struct {
	reader     Reader
	translator localization.SeedTranslator
}

func NewHandler(reader Reader, translators ...localization.SeedTranslator) (*Handler, error) {
	if reader == nil {
		return nil, ErrInvalidProfileHandler
	}
	var translator localization.SeedTranslator
	if len(translators) != 0 {
		translator = translators[0]
	}
	return &Handler{reader: reader, translator: translator}, nil
}

func (handler *Handler) GetProfile(c *gin.Context) {
	if handler == nil || handler.reader == nil || c == nil || c.Request == nil {
		if c != nil {
			if c.Request == nil {
				c.AbortWithStatus(nethttp.StatusInternalServerError)
				return
			}
			fail(c, apperr.New(apperr.CodeInternalServer, "profile unavailable", ErrInvalidProfileHandler))
		}
		return
	}
	userID, ok := authctx.UserID(c.Request.Context())
	if !ok {
		fail(c, apperr.New(apperr.CodeUnauthorized, "authentication required", nil))
		return
	}
	profile, err := handler.reader.Get(c.Request.Context(), userID)
	if err != nil {
		fail(c, err)
		return
	}
	handler.localize(c.Request.Context(), profile)
	response.SuccessResponse(c, apperr.CodeSuccess, profile)
}

func (handler *Handler) localize(ctx context.Context, profile *identitydto.ProfileResponse) {
	if profile == nil {
		return
	}
	if profile.Cultivation != nil {
		cultivation := profile.Cultivation
		cultivation.Level.Name = localization.LocalizeSeed(ctx, handler.translator, "level", cultivation.Level.Name)
		cultivation.Level.NextName = localization.LocalizeSeed(ctx, handler.translator, "level", cultivation.Level.NextName)
		cultivation.Rank.Name = localization.LocalizeSeed(ctx, handler.translator, "rank", cultivation.Rank.Name)
		cultivation.Rank.NextName = localization.LocalizeSeed(ctx, handler.translator, "rank", cultivation.Rank.NextName)
		localizeTrait := func(trait *identitydto.TraitInfo) {
			if trait == nil {
				return
			}
			trait.Name = localization.LocalizeSeed(ctx, handler.translator, "trait", trait.Name)
			trait.Description = localization.LocalizeSeed(ctx, handler.translator, "trait", trait.Description)
			trait.RarityName = localization.LocalizeSeed(ctx, handler.translator, "rarity", trait.RarityName)
		}
		localizeTrait(cultivation.RootBone)
		for index := range cultivation.Talents {
			localizeTrait(&cultivation.Talents[index])
		}
	}
	if profile.ProblemStats != nil {
		stats := profile.ProblemStats
		for index := range stats.ByDifficulty {
			stats.ByDifficulty[index].Name = localization.LocalizeSeed(ctx, handler.translator, "difficulty", stats.ByDifficulty[index].Name)
		}
		for tagIndex := range stats.ByTag {
			tag := &stats.ByTag[tagIndex]
			tag.Name = localization.LocalizeSeed(ctx, handler.translator, "tag", tag.Name)
			for elementIndex := range tag.Elements {
				tag.Elements[elementIndex].Name = localization.LocalizeSeed(ctx, handler.translator, "element", tag.Elements[elementIndex].Name)
			}
		}
	}
}

func fail(c *gin.Context, err error) {
	_ = c.Error(err)
	response.ErrorResponse(c, apperr.CodeInternalServer, err)
	c.Abort()
}

var _ identityhttp.ProfileHandler = (*Handler)(nil)
