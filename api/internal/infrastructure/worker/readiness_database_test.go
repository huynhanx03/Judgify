package worker

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestReadinessSnapshotsExportOnlyDerivedBoundedState(t *testing.T) {
	t.Parallel()
	timestamp := reflect.TypeOf(time.Time{})
	for _, snapshot := range []any{
		PersistentReadinessSnapshot{},
		RuntimeReadinessSnapshot{},
		CapacityReadinessSnapshot{},
	} {
		snapshotType := reflect.TypeOf(snapshot)
		for index := 0; index < snapshotType.NumField(); index++ {
			field := snapshotType.Field(index)
			if field.IsExported() && field.Type == timestamp {
				t.Fatalf(
					"%s exports raw timestamp field %s",
					snapshotType.Name(),
					field.Name,
				)
			}
		}
	}
}

func TestWorkerLeaseReadinessSQLRequiresThePersistedCurrentRunLease(t *testing.T) {
	t.Parallel()
	for _, required := range []string{
		"COALESCE(bool_and(",
		"run.lease_owner = $5",
		"octet_length(run.lease_token_hash) = 32",
		"run.lease_until IS NOT NULL",
		"run.lease_until > $3",
		"run.heartbeat_at IS NOT NULL",
		"run.heartbeat_at >= $4",
		"run.heartbeat_at <= $3",
		"run.status_id = $6",
		"run.worker_id = $1",
		"run.worker_boot_id = $2",
	} {
		if !strings.Contains(workerLeaseReadinessSQL, required) {
			t.Fatalf("lease readiness SQL missing fail-closed guard %q", required)
		}
	}
	for _, removed := range []string{"judge_attempts", "judge_jobs"} {
		if strings.Contains(workerLeaseReadinessSQL, removed) {
			t.Fatalf("run readiness SQL depends on removed table %q", removed)
		}
	}
}
