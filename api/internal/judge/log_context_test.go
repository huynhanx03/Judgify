package judge

import (
	"context"
	"testing"

	"github.com/google/uuid"
	commonlogger "github.com/huynhanx03/judgify/internal/platform/logging"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	submissionports "github.com/huynhanx03/judgify/internal/ports"
	submissionentity "github.com/huynhanx03/judgify/internal/submission/domain"
)

func TestLeaseLogContextCarriesDurableIdentityWithoutCapability(t *testing.T) {
	t.Parallel()

	core, logs := observer.New(zap.DebugLevel)
	ctx := commonlogger.WithContext(context.Background(), zap.New(core))
	lease := submissionports.RunLease{
		Dispatch: submissionentity.RunDispatch{
			SubmissionID: uuid.MustParse("00000000-0000-7000-8000-000000000002"),
			RunID:        uuid.MustParse("00000000-0000-7000-8000-000000000003"),
			RunNumber:    7,
			OriginCID:    "job-origin-cid",
		},
		Attempt: submissionentity.RunAttempt{
			ID:            uuid.MustParse("00000000-0000-7000-8000-000000000004"),
			AttemptNumber: 2,
		},
		LeaseOwner: "worker-1",
		LeaseToken: []byte("raw-lease-capability"),
	}

	ctx = leaseLogContext(ctx, lease)
	commonlogger.FromContext(ctx).Info("lease operation")

	entries := logs.FilterMessage("lease operation").All()
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	fields := entries[0].ContextMap()
	if fields["correlation_id"] != "job-origin-cid" {
		t.Fatalf("correlation_id = %v, want job-origin-cid", fields["correlation_id"])
	}
	for _, forbidden := range []string{
		"run_id", "submission_id", "run_id", "attempt_id",
		"run_number", "attempt", "lease_token", "lease_owner",
	} {
		if _, exists := fields[forbidden]; exists {
			t.Fatalf("lease capability field %q was logged", forbidden)
		}
	}
}
