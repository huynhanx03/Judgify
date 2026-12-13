package db

import (
	"context"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"

	"github.com/huynhanx03/judgify/internal/ent/desiredschema"
	entauthoring "github.com/huynhanx03/judgify/internal/ent/schema"
)

func TestSchemaSubmissionRunsOwnEvaluationIdentityAndExecutionSnapshot(t *testing.T) {
	ddl := submissionJudgeDDL(t)

	for _, fragment := range []string{
		`CREATE UNIQUE INDEX "submissionrun_submission_id_run_number" ON "submission_runs" ("submission_id", "run_number")`,
		`CREATE UNIQUE INDEX "submission_runs_active_identity" ON "submission_runs" ("id", "submission_id", "run_number")`,
		`CREATE VIEW "submission_run_execution"`,
		`run.run_number,`,
		`run.execution_checksum,`,
		`CONSTRAINT "submissions_contest_problem_snapshot_fkey" FOREIGN KEY ("contest_problem_id", "contest_id", "problem_id") REFERENCES "contest_problems" ("id", "contest_id", "problem_id")`,
		`CONSTRAINT "user_problem_solves_active_run_fkey" FOREIGN KEY ("active_run_id", "active_submission_id") REFERENCES "submission_runs" ("id", "submission_id")`,
	} {
		if !strings.Contains(ddl, fragment) {
			t.Errorf("desired schema is missing exact identity: %s", fragment)
		}
	}
	for _, obsolete := range []string{`"judge_specs"`, `"judge_attempts"`, `"judge_test_results"`} {
		if strings.Contains(ddl, obsolete) {
			t.Errorf("desired schema still persists obsolete judge table %s", obsolete)
		}
	}
	for _, obsolete := range []string{"run.run_number AS generation", "run.execution_checksum AS spec_checksum", "run.id AS job_id"} {
		if strings.Contains(ddl, obsolete) {
			t.Errorf("execution view still exposes legacy alias %q", obsolete)
		}
	}
}

func TestSchemaRunLeasePersistsOnlyFencedSecretHash(t *testing.T) {
	hashFound := false
	for _, schemaField := range (entauthoring.SubmissionRun{}).Fields() {
		descriptor := schemaField.Descriptor()
		if descriptor.Name == "lease_token" {
			t.Error("submission run schema persists a raw lease token")
		}
		if descriptor.Name == "lease_token_hash" {
			hashFound = true
			if !descriptor.Sensitive {
				t.Error("submission run lease token hash is not sensitive")
			}
		}
	}
	if !hashFound {
		t.Fatal("submission run schema is missing lease_token_hash")
	}
	check := schemaChecks(t, entauthoring.SubmissionRun{}.Annotations())["submission_run_lease_identity"]
	if !strings.Contains(check, "octet_length(lease_token_hash) = 32") {
		t.Errorf("lease hash physical bound is missing from %q", check)
	}
}

func TestSchemaSolveVersionsAndPointersAreDatabaseEnforced(t *testing.T) {
	projection := schemaChecks(t, entauthoring.UserProblemSolve{}.Annotations())
	for _, required := range []string{
		"status = 'unsolved'",
		"active_run_id IS NULL",
		"status = 'solved'",
		"active_run_id IS NOT NULL",
	} {
		if !strings.Contains(projection["user_problem_solve_pointer_invariant"], required) {
			t.Errorf("solve pointer check %q is missing %q", projection["user_problem_solve_pointer_invariant"], required)
		}
	}

	ddl := submissionJudgeDDL(t)
	for _, symbol := range []string{
		"user_problem_solves_active_submission_fkey",
		"user_problem_solves_active_run_fkey",
		"user_problem_solves_user_fkey",
		"user_problem_solves_problem_fkey",
	} {
		if !strings.Contains(ddl, `CONSTRAINT "`+symbol+`" FOREIGN KEY`) {
			t.Errorf("desired schema is missing solve ownership constraint %s", symbol)
		}
	}
	if strings.Contains(ddl, `"active_problem_version_id" uuid`) ||
		strings.Contains(ddl, `"reward_facts" jsonb`) {
		t.Fatal("solve projection duplicates facts available from its active run")
	}
}

func TestSchemaOwnerProblemHistoryHasSeekIndexes(t *testing.T) {
	indexes := (entauthoring.Submission{}).Indexes()
	for _, expected := range [][]string{
		{"user_id", "problem_id", "created_at", "id"},
		{"user_id", "problem_id", "contest_id", "created_at", "id"},
	} {
		found := false
		for _, schemaIndex := range indexes {
			descriptor := schemaIndex.Descriptor()
			if len(descriptor.Fields) != len(expected) {
				continue
			}
			matches := true
			for index, field := range expected {
				if descriptor.Fields[index] != field {
					matches = false
					break
				}
			}
			if matches {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("submission schema is missing owner history index %v", expected)
		}
	}
}

func submissionJudgeDDL(t *testing.T) string {
	t.Helper()
	t.Chdir("../../../../..")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	state, err := desiredschema.Load(ctx)
	if err != nil {
		t.Fatalf("load desired schema: %v", err)
	}
	ddl, err := state.DDL(ctx)
	if err != nil {
		t.Fatalf("emit desired schema: %v", err)
	}
	return ddl
}

func schemaChecks(t *testing.T, annotations []entschema.Annotation) map[string]string {
	t.Helper()
	for _, annotation := range annotations {
		if sqlAnnotation, ok := annotation.(*entsql.Annotation); ok {
			return sqlAnnotation.Checks
		}
	}
	t.Fatal("Ent SQL checks annotation is missing")
	return nil
}
