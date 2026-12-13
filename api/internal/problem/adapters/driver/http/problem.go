package http

import (
	"context"
	"errors"

	"github.com/huynhanx03/go-common/pkg/common/apperr"
	"github.com/huynhanx03/go-common/pkg/common/http/handler"
	d "github.com/huynhanx03/go-common/pkg/dto"

	"github.com/huynhanx03/judgify/internal/authctx"
	"github.com/huynhanx03/judgify/internal/localization"
	"github.com/huynhanx03/judgify/internal/ports"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	entity "github.com/huynhanx03/judgify/internal/problem/domain"
)

// ProblemHandler defines the problem HTTP handler interface.
type ProblemHandler interface {
	Find(ctx context.Context, req *d.QueryOptions) (*d.Paginated[*ProblemResponse], error)
	Get(ctx context.Context, req *problemIDRequest) (*ProblemResponse, error)
	FindForAdmin(ctx context.Context, req *d.QueryOptions) (*d.Paginated[*ProblemResponse], error)
	GetAdmin(ctx context.Context, req *problemIDRequest) (*ProblemResponse, error)
	Create(ctx context.Context, req *CreateProblemRequest) (*ProblemResponse, error)
	GetAuthoringCatalog(ctx context.Context) (*ProblemAuthoringCatalogResponse, error)
	GetAuthoring(ctx context.Context, req *problemIDRequest) (*ProblemAuthoringStateResponse, error)
	Save(ctx context.Context, req *SaveProblemRequest) (*ProblemSaveReceipt, error)
	Archive(ctx context.Context, req *ArchiveProblemRequest) (*ProblemPublicationResponse, error)
	Restore(ctx context.Context, req *RestoreProblemRequest) (*ProblemPublicationResponse, error)
	Rollback(ctx context.Context, req *RollbackProblemRequest) (*ProblemPublicationResponse, error)
}

type problemHandler struct {
	handler.BaseHandler
	problemService   ports.ProblemService
	authoring        ports.AuthoringQuery
	authoringCatalog ports.AuthoringCatalogQuery
	saves            ports.ProblemSaveService
	publication      ports.PublicationService
	translator       localization.SeedTranslator
}

// NewProblemHandler creates a new ProblemHandler instance.
func NewProblemHandler(problemService ports.ProblemService, translators ...localization.SeedTranslator) ProblemHandler {
	var translator localization.SeedTranslator
	if len(translators) != 0 {
		translator = translators[0]
	}
	return &problemHandler{problemService: problemService, translator: translator}
}

func NewProblemHandlerWithAuthoring(
	problemService ports.ProblemService,
	authoring ports.AuthoringQuery,
	authoringCatalog ports.AuthoringCatalogQuery,
	saves ports.ProblemSaveService,
	publication ports.PublicationService,
	translators ...localization.SeedTranslator,
) ProblemHandler {
	var translator localization.SeedTranslator
	if len(translators) != 0 {
		translator = translators[0]
	}
	return &problemHandler{
		problemService:   problemService,
		authoring:        authoring,
		authoringCatalog: authoringCatalog,
		saves:            saves,
		publication:      publication,
		translator:       translator,
	}
}

func (h *problemHandler) Find(ctx context.Context, req *d.QueryOptions) (*d.Paginated[*ProblemResponse], error) {
	results, err := h.problemService.Find(ctx, req)
	if err != nil {
		return nil, err
	}
	responses := d.MapPaginated(results, toProblemResponse)
	if responses != nil && responses.Records != nil {
		for _, response := range *responses.Records {
			h.localize(ctx, response)
		}
	}
	if responses.Records == nil || *responses.Records == nil {
		empty := []*ProblemResponse{}
		responses.Records = &empty
	}
	return responses, nil
}

func (h *problemHandler) Get(ctx context.Context, req *problemIDRequest) (*ProblemResponse, error) {
	id, err := toProblemID(req)
	if err != nil {
		return nil, err
	}
	result, err := h.problemService.Get(ctx, id)
	response := toProblemResponse(result)
	h.localize(ctx, response)
	return response, err
}

func (h *problemHandler) FindForAdmin(ctx context.Context, req *d.QueryOptions) (*d.Paginated[*ProblemResponse], error) {
	results, err := h.problemService.FindForAdmin(ctx, req)
	if err != nil {
		return nil, err
	}
	responses := d.MapPaginated(results, toProblemResponse)
	if responses != nil && responses.Records != nil {
		for _, response := range *responses.Records {
			h.localize(ctx, response)
		}
	}
	if responses.Records == nil || *responses.Records == nil {
		empty := []*ProblemResponse{}
		responses.Records = &empty
	}
	return responses, nil
}

func (h *problemHandler) GetAdmin(ctx context.Context, req *problemIDRequest) (*ProblemResponse, error) {
	id, err := toProblemID(req)
	if err != nil {
		return nil, err
	}
	result, err := h.problemService.GetAdmin(ctx, id)
	response := toProblemResponse(result)
	h.localize(ctx, response)
	return response, err
}

func (h *problemHandler) Create(ctx context.Context, req *CreateProblemRequest) (*ProblemResponse, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.New(apperr.CodeUnauthorized, "user id not found in context", nil)
	}

	command, err := toCreateProblemCommand(req)
	if err != nil {
		return nil, err
	}
	result, err := h.problemService.Create(ctx, userID, &command)
	response := toProblemResponse(result)
	h.localize(ctx, response)
	return response, err
}

func (h *problemHandler) localize(ctx context.Context, response *ProblemResponse) {
	if response == nil {
		return
	}
	localizeDifficulty(ctx, h.translator, response.Difficulty)
	for _, tag := range response.Tags {
		localizeTag(ctx, h.translator, tag)
	}
}

func (h *problemHandler) GetAuthoringCatalog(
	ctx context.Context,
) (*ProblemAuthoringCatalogResponse, error) {
	if h == nil || h.authoringCatalog == nil || ctx == nil {
		return nil, apperr.New(
			apperr.CodeInternalServer,
			"problem authoring catalog is unavailable",
			ports.ErrInvalidAuthoringCatalog,
		)
	}
	catalog, err := h.authoringCatalog.GetCatalog(ctx)
	if err != nil {
		return nil, err
	}
	runtimes := make(
		[]ProblemAuthoringRuntimeResponse,
		len(catalog.Runtimes),
	)
	for index, runtime := range catalog.Runtimes {
		runtimes[index] = ProblemAuthoringRuntimeResponse{
			Key:            runtime.Key,
			Language:       runtime.Language,
			DisplayName:    runtime.DisplayName,
			ProfileVersion: runtime.ProfileVersion,
		}
	}
	checkers := make(
		[]ProblemAuthoringCheckerResponse,
		len(catalog.Checkers),
	)
	for index, checker := range catalog.Checkers {
		checkers[index] = ProblemAuthoringCheckerResponse{
			Key:        checker.Key,
			Version:    checker.Version,
			ConfigKind: string(checker.ConfigKind),
		}
	}
	capabilities := make(
		[]ProblemAuthoringCapabilityResponse,
		len(catalog.Capabilities),
	)
	for index, capability := range catalog.Capabilities {
		capabilities[index] = ProblemAuthoringCapabilityResponse{
			RuntimeKey:     capability.RuntimeKey,
			CheckerKey:     capability.CheckerKey,
			CheckerVersion: capability.CheckerVersion,
		}
	}
	return &ProblemAuthoringCatalogResponse{
		ReleaseID:      catalog.ReleaseID,
		CatalogVersion: catalog.CatalogVersion,
		Runtimes:       runtimes,
		Checkers:       checkers,
		Capabilities:   capabilities,
		Policy: ProblemAuthoringPolicyResponse{
			TitleMaximumBytes:     catalog.Policy.TitleMaximumBytes,
			StatementMaximumBytes: catalog.Policy.StatementMaximumBytes,
			ReasonMaximumBytes:    catalog.Policy.ReasonMaximumBytes,
			TestAssetMaximumBytes: catalog.Policy.TestAssetMaximumBytes,
			MaximumTestcases:      catalog.Policy.MaximumTestcases,
			MaximumGroups:         catalog.Policy.MaximumGroups,
			MaximumTags:           catalog.Policy.MaximumTags,
			MaximumRuntimes:       catalog.Policy.MaximumRuntimes,
			CPUTimeMilliseconds:   numericPolicyResponse(catalog.Policy.CPUTimeMilliseconds),
			WallTimeMilliseconds:  numericPolicyResponse(catalog.Policy.WallTimeMilliseconds),
			MemoryKilobytes:       numericPolicyResponse(catalog.Policy.MemoryKilobytes),
			OutputBytes:           numericPolicyResponse(catalog.Policy.OutputBytes),
			ProcessCount:          numericPolicyResponse(catalog.Policy.ProcessCount),
		},
	}, nil
}

func numericPolicyResponse(
	value ports.AuthoringNumericPolicy,
) ProblemAuthoringNumericPolicyResponse {
	return ProblemAuthoringNumericPolicyResponse{
		Default: value.Default,
		Minimum: value.Minimum,
		Maximum: value.Maximum,
	}
}

func (h *problemHandler) GetAuthoring(
	ctx context.Context,
	req *problemIDRequest,
) (*ProblemAuthoringStateResponse, error) {
	if h == nil || h.authoring == nil || req == nil {
		return nil, apperr.New(
			apperr.CodeBadRequest,
			"problem authoring query is required",
			nil,
		)
	}
	problemID, err := toProblemID(req)
	if err != nil {
		return nil, err
	}
	state, err := h.authoring.GetAuthoringState(ctx, problemID)
	if err != nil {
		return nil, authoringHTTPError(err)
	}
	groups := make(
		[]AuthoringTestcaseGroupResponse,
		len(state.Groups),
	)
	for groupIndex, group := range state.Groups {
		groups[groupIndex] = AuthoringTestcaseGroupResponse{
			StopOnFailure: group.StopOnFailure,
			Cases: make(
				[]AuthoringTestcaseResponse,
				len(group.Cases),
			),
		}
		for caseIndex, testcase := range group.Cases {
			groups[groupIndex].Cases[caseIndex] =
				AuthoringTestcaseResponse{
					TestCaseID:     testcase.TestCaseID.String(),
					Kind:           testcase.Kind,
					Input:          testcase.Input,
					ExpectedOutput: testcase.ExpectedOutput,
				}
		}
	}
	versions := make([]ProblemVersionResponse, len(state.Versions))
	for index, version := range state.Versions {
		versions[index] = ProblemVersionResponse{
			ProblemVersionID: version.ID.String(),
			Version:          version.Version,
			CreatedAt:        version.CreatedAt,
			Current:          version.Current,
		}
	}
	return &ProblemAuthoringStateResponse{
		ProblemID:         state.ProblemID.String(),
		Status:            state.Status,
		Version:           state.Version,
		Title:             state.Title,
		StatementMarkdown: state.StatementMarkdown,
		DifficultyID:      state.DifficultyID.String(),
		TagIDs:            stringIDs(state.TagIDs),
		CPUTimeLimitMs:    state.Limits.CPUTimeMilliseconds,
		WallTimeLimitMs:   state.Limits.WallTimeMilliseconds,
		MemoryLimitKb:     state.Limits.MemoryKilobytes,
		OutputLimitBytes:  state.Limits.OutputBytes,
		ProcessLimit:      state.Limits.ProcessCount,
		CheckerKey:        state.CheckerKey,
		CheckerVersion:    state.CheckerVersion,
		CheckerConfig:     append([]byte(nil), state.CheckerConfig...),
		AllowedRuntimeKeys: append(
			[]string(nil),
			state.AllowedRuntimeKeys...,
		),
		ArtifactStatus: state.ArtifactStatus,
		ArtifactDiagnostics: append(
			[]string{},
			state.ArtifactDiagnostics...,
		),
		SavedAt:  state.SavedAt,
		Versions: versions,
		Groups:   groups,
	}, nil
}

func (h *problemHandler) Save(ctx context.Context, req *SaveProblemRequest) (*ProblemSaveReceipt, error) {
	if h == nil || h.saves == nil || req == nil {
		return nil, apperr.New(apperr.CodeBadRequest, "problem save request is required", nil)
	}
	command, err := toSaveProblemCommand(req)
	if err != nil {
		return nil, err
	}
	result, err := h.saves.Save(ctx, command)
	if err != nil {
		return nil, authoringHTTPError(err)
	}
	diagnostics := make([]string, len(result.Diagnostics))
	for index, diagnostic := range result.Diagnostics {
		diagnostics[index] = diagnostic.Code
	}
	return &ProblemSaveReceipt{
		ProblemID:           result.ProblemID.String(),
		ProblemVersionID:    result.ProblemVersionID.String(),
		Version:             result.Version,
		Status:              result.Status,
		ArtifactStatus:      result.ArtifactStatus,
		ArtifactDiagnostics: diagnostics,
		SavedAt:             result.SavedAt,
	}, nil
}

func (h *problemHandler) Archive(ctx context.Context, req *ArchiveProblemRequest) (*ProblemPublicationResponse, error) {
	if h == nil || h.publication == nil || req == nil {
		return nil, apperr.New(apperr.CodeBadRequest, "problem archive request is required", nil)
	}
	command, err := toArchiveCommand(req)
	if err != nil {
		return nil, err
	}
	result, err := h.publication.Archive(ctx, command)
	if err != nil {
		return nil, authoringHTTPError(err)
	}
	if result.Current == nil {
		return nil, apperr.New(apperr.CodeInternalServer, "archived problem version is unavailable", nil)
	}
	return &ProblemPublicationResponse{
		ProblemID:        result.ID.String(),
		ProblemVersionID: result.Current.ProblemVersionID.String(),
		Version:          result.Version,
		Status:           problemcontract.StatusArchived,
		SavedAt:          result.UpdatedAt,
	}, nil
}

func (h *problemHandler) Restore(ctx context.Context, req *RestoreProblemRequest) (*ProblemPublicationResponse, error) {
	if h == nil || h.publication == nil || req == nil {
		return nil, apperr.New(apperr.CodeBadRequest, "problem restore request is required", nil)
	}
	command, err := toRestoreCommand(req)
	if err != nil {
		return nil, err
	}
	result, err := h.publication.Restore(ctx, command)
	if err != nil {
		return nil, authoringHTTPError(err)
	}
	if result.Current == nil {
		return nil, apperr.New(apperr.CodeInternalServer, "restored problem version is unavailable", nil)
	}
	return &ProblemPublicationResponse{
		ProblemID:        result.ID.String(),
		ProblemVersionID: result.Current.ProblemVersionID.String(),
		Version:          result.Version,
		Status:           problemcontract.StatusPublished,
		SavedAt:          result.UpdatedAt,
	}, nil
}

func (h *problemHandler) Rollback(ctx context.Context, req *RollbackProblemRequest) (*ProblemPublicationResponse, error) {
	if h == nil || h.publication == nil || req == nil {
		return nil, apperr.New(apperr.CodeBadRequest, "problem rollback request is required", nil)
	}
	command, err := toRollbackCommand(req)
	if err != nil {
		return nil, err
	}
	result, err := h.publication.Rollback(ctx, command)
	if err != nil {
		return nil, authoringHTTPError(err)
	}
	return &ProblemPublicationResponse{
		ProblemID:             result.ProblemID.String(),
		ProblemVersionID:      result.ProblemVersionID.String(),
		RestoredFromVersionID: result.RestoredFromVersionID.String(),
		Version:               result.Version,
		Status:                result.Status,
		SavedAt:               result.SavedAt,
	}, nil
}

func authoringHTTPError(err error) error {
	switch {
	case errors.Is(err, ports.ErrProblemSaveConflict), errors.Is(err, ports.ErrPublicationConflict):
		return apperr.New(apperr.CodeConflict, "problem changed; refresh and try again", err)
	case errors.Is(err, ports.ErrRuntimeProfileUnavailable),
		errors.Is(err, ports.ErrCheckerProfileUnavailable),
		errors.Is(err, ports.ErrExecutionCapabilityUnavailable):
		return apperr.New(apperr.CodeConflict, "problem authoring catalog changed; refresh and try again", err)
	case errors.Is(err, ports.ErrAuthoringCatalogChanged):
		return apperr.New(
			apperr.CodeConflict,
			"problem authoring catalog changed; refresh and try again",
			err,
		).WithDetails(map[string]any{"reason": "authoring_catalog_changed"})
	case errors.Is(err, ports.ErrProblemSaveNotFound), errors.Is(err, ports.ErrPublicationNotFound):
		return apperr.New(apperr.CodeNotFound, "problem authoring state was not found", err)
	case errors.Is(err, ports.ErrAuthoringStateNotFound):
		return apperr.New(apperr.CodeNotFound, "problem authoring state was not found", err)
	case errors.Is(err, ports.ErrProblemSaveDenied), errors.Is(err, ports.ErrPublicationDenied):
		return apperr.New(apperr.CodeForbidden, "problem operation is not allowed", err)
	case errors.Is(err, ports.ErrAuthoringStateDenied):
		return apperr.New(apperr.CodeForbidden, "problem authoring state is not allowed", err)
	case errors.Is(err, ports.ErrInvalidProblemSave), errors.Is(err, ports.ErrInvalidPublication), errors.Is(err, ports.ErrInvalidAuthoringQuery), errors.Is(err, ports.ErrInvalidCheckerConfiguration), errors.Is(err, entity.ErrProblemArchived):
		return apperr.New(apperr.CodeBadRequest, "problem authoring request is invalid", err)
	default:
		return err
	}
}
