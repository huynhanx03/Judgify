package http

import (
	"context"

	"github.com/huynhanx03/judgify/internal/localization"
)

func (h *submissionHandler) localizeSubmission(ctx context.Context, value *submissionResponse) {
	if value == nil {
		return
	}
	value.StatusName, value.StatusDescription = h.localizedStatus(
		ctx, value.Status, value.statusNameKey, value.statusDescriptionKey,
	)
	for index := range value.TestResults {
		result := &value.TestResults[index]
		result.StatusName, result.StatusDescription = h.localizedStatus(
			ctx, result.Status, result.statusNameKey, result.statusDescriptionKey,
		)
	}
}

func (h *submissionHandler) localizeSubmissionSummaries(
	ctx context.Context,
	values []*submissionSummaryResponse,
) {
	for _, value := range values {
		if value == nil {
			continue
		}
		value.StatusName, value.StatusDescription = h.localizedStatus(
			ctx, value.Status, value.statusNameKey, value.statusDescriptionKey,
		)
	}
}

func (h *submissionHandler) localizeAdminSubmissionSummaries(
	ctx context.Context,
	values []*adminSubmissionSummaryResponse,
) {
	for _, value := range values {
		h.localizeAdminSubmissionSummary(ctx, value)
	}
}

func (h *submissionHandler) localizeAdminSubmissionSummary(
	ctx context.Context,
	value *adminSubmissionSummaryResponse,
) {
	if value == nil {
		return
	}
	value.StatusName, value.StatusDescription = h.localizedStatus(
		ctx, value.Status, value.statusNameKey, value.statusDescriptionKey,
	)
}

func (h *submissionHandler) localizedStatus(
	ctx context.Context,
	code, nameKey, descriptionKey string,
) (string, string) {
	name := code
	if h.translator == nil {
		return name, ""
	}
	if nameKey != "" {
		translated := localization.LocalizeSeed(ctx, h.translator, "status", nameKey)
		if translated != nameKey {
			name = translated
		}
	}
	var description string
	if descriptionKey != "" {
		translated := localization.LocalizeSeed(ctx, h.translator, "status", descriptionKey)
		if translated != descriptionKey {
			description = translated
		}
	}
	return name, description
}
