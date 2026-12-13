// Package schemaextras owns reviewed PostgreSQL objects that Ent and the
// open-source Atlas schema inspector cannot model.
package schemaextras

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const appendOnlyFunctionName = "judgify_reject_append_only_mutation"

var (
	postgresIdentifierPattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)
	judgifyAppendOnlyTables   = []string{
		"audit_logs",
		"content_render_artifacts",
		"content_render_sources",
		"contest_content_revisions",
		"cultivation_catalog_revisions",
		"judge_worker_capabilities",
		"material_versions",
		"notification_campaign_interactions",
		"notification_campaign_versions",
		"operation_batches",
		"problem_versions",
		"progression_ledger_entries",
		"reward_rule_revisions",
		"submission_test_results",
		"trait_effect_revisions",
	}
)

// JudgifyAppendOnlyDDL returns the canonical trigger function and trigger set
// for every durable append-only table. schema is empty for Atlas desired-state
// SQL and "public" for the checked migration baseline.
func JudgifyAppendOnlyDDL(schema string) (string, error) {
	return PostgreSQLAppendOnlyDDL(schema, appendOnlyFunctionName, judgifyAppendOnlyTables...)
}

// AppendOnlyTables returns an owned copy of the protected table catalog.
func AppendOnlyTables() []string {
	return append([]string(nil), judgifyAppendOnlyTables...)
}

// JudgifyMigrationFooterDDL returns every reviewed PostgreSQL object that the
// Atlas OSS relational diff cannot model. Baseline generation must append this
// value as one unit so trigger coverage and least-privilege grants cannot
// drift into independently maintained SQL fragments.
func JudgifyMigrationFooterDDL(schema string, contestDraftStatusID int) (string, error) {
	appendOnlyDDL, err := JudgifyAppendOnlyDDL(schema)
	if err != nil {
		return "", err
	}
	contestProblemDDL, err := JudgifyContestProblemDDL(schema, contestDraftStatusID)
	if err != nil {
		return "", err
	}
	commandReceiptDDL, err := JudgifyCommandReceiptDDL(schema)
	if err != nil {
		return "", err
	}
	commandReceiptIndexesDDL, err := JudgifyCommandReceiptIndexesDDL(schema)
	if err != nil {
		return "", err
	}
	aclDDL, err := JudgifyAppendOnlyACLDDL(schema)
	if err != nil {
		return "", err
	}
	commandReceiptACL, err := JudgifyCommandReceiptACLDDL(schema)
	if err != nil {
		return "", err
	}
	viewDDL, err := SubmissionRunExecutionViewDDL(schema)
	if err != nil {
		return "", err
	}
	outboxPayloadDDL, err := JudgifyOutboxPayloadDDL(schema)
	if err != nil {
		return "", err
	}
	return appendOnlyDDL + "\n\n" + contestProblemDDL + "\n\n" + commandReceiptDDL + "\n\n" + commandReceiptIndexesDDL + "\n\n" + outboxPayloadDDL + "\n\n" + viewDDL + "\n\n" + aclDDL + "\n\n" + commandReceiptACL, nil
}

// JudgifyContestProblemDDL permits edits only while the parent contest is a
// draft. Publishing may fill a previously empty snapshot once; afterward the
// selected problem and pinned judge snapshot remain immutable.
func JudgifyContestProblemDDL(schema string, draftStatusID int) (string, error) {
	if schema != "" && !postgresIdentifierPattern.MatchString(schema) {
		return "", errors.New("schema extras: invalid PostgreSQL schema identifier")
	}
	if draftStatusID < 1 {
		return "", errors.New("schema extras: invalid contest draft status")
	}
	table := qualify(schema, "contest_problems")
	contests := qualify(schema, "contests")
	function := qualify(schema, "judgify_guard_contest_problem_mutation")
	return fmt.Sprintf(`CREATE FUNCTION %s()
RETURNS trigger
LANGUAGE plpgsql
AS $contest_problem_guard$
DECLARE
  parent_status integer;
BEGIN
  IF TG_OP = 'TRUNCATE' THEN
    RAISE EXCEPTION 'contest problems cannot be truncated' USING ERRCODE = '55000';
  END IF;

  IF TG_OP = 'DELETE' THEN
    SELECT status_id INTO parent_status
    FROM %s WHERE id = OLD.contest_id FOR UPDATE;
    IF NOT FOUND THEN
      RETURN OLD;
    END IF;
    IF parent_status <> %d OR OLD.snapshot_checksum IS NOT NULL THEN
      RAISE EXCEPTION 'contest problem can only be deleted from a draft contest' USING ERRCODE = '55000';
    END IF;
    RETURN OLD;
  END IF;

  SELECT status_id INTO parent_status
  FROM %s WHERE id = NEW.contest_id FOR UPDATE;
  IF NOT FOUND OR parent_status <> %d THEN
    RAISE EXCEPTION 'contest problem can only change while its contest is a draft' USING ERRCODE = '55000';
  END IF;

  IF TG_OP = 'INSERT' THEN
    IF NEW.snapshot_checksum IS NOT NULL THEN
      RAISE EXCEPTION 'contest problem snapshot must be frozen during publication' USING ERRCODE = '55000';
    END IF;
    RETURN NEW;
  END IF;

  IF NEW.id IS DISTINCT FROM OLD.id
     OR NEW.contest_id IS DISTINCT FROM OLD.contest_id
     OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
    RAISE EXCEPTION 'contest problem identity is immutable' USING ERRCODE = '55000';
  END IF;
  IF OLD.snapshot_checksum IS NOT NULL THEN
    RAISE EXCEPTION 'published contest problem snapshot is immutable' USING ERRCODE = '55000';
  END IF;
  IF NEW.snapshot_checksum IS NOT NULL
     AND ROW(NEW.problem_id, NEW.display_order, NEW.alias, NEW.points, NEW.penalty_policy, NEW.visible_before_start)
         IS DISTINCT FROM
         ROW(OLD.problem_id, OLD.display_order, OLD.alias, OLD.points, OLD.penalty_policy, OLD.visible_before_start) THEN
    RAISE EXCEPTION 'snapshot publication cannot change contest problem selection' USING ERRCODE = '55000';
  END IF;
  RETURN NEW;
END;
$contest_problem_guard$;

CREATE TRIGGER contest_problems_mutation_guard
BEFORE INSERT OR UPDATE OR DELETE ON %s
FOR EACH ROW EXECUTE FUNCTION %s();

CREATE TRIGGER contest_problems_truncate_guard
BEFORE TRUNCATE ON %s
FOR EACH STATEMENT EXECUTE FUNCTION %s();`,
		function, contests, draftStatusID, contests, draftStatusID, table, function, table, function,
	), nil
}

// JudgifyCommandReceiptDDL keeps operation-control receipts immutable while
// allowing the identity receipt recovery and expiry transitions.
func JudgifyCommandReceiptDDL(schema string) (string, error) {
	if schema != "" && !postgresIdentifierPattern.MatchString(schema) {
		return "", errors.New("schema extras: invalid PostgreSQL schema identifier")
	}
	table := qualify(schema, "command_receipts")
	function := qualify(schema, "judgify_guard_command_receipt_mutation")
	return fmt.Sprintf(`CREATE FUNCTION %s()
RETURNS trigger
LANGUAGE plpgsql
AS $command_receipt_guard$
BEGIN
  IF TG_OP = 'TRUNCATE' THEN
    RAISE EXCEPTION 'command_receipts cannot be truncated' USING ERRCODE = '55000';
  ELSIF TG_OP = 'DELETE' THEN
    IF OLD.receipt_type IN ('auth.session_command.v1', 'auth.recovery_contact.v1')
       AND OLD.expires_at IS NOT NULL AND OLD.expires_at <= clock_timestamp() THEN
      RETURN OLD;
    END IF;
    RAISE EXCEPTION 'command receipt type %% cannot be deleted', OLD.receipt_type USING ERRCODE = '55000';
  END IF;

  IF OLD.receipt_type IN ('operation.control.v1', 'material.command.v1') THEN
    RAISE EXCEPTION 'command receipt type %% is append-only', OLD.receipt_type USING ERRCODE = '55000';
  END IF;
  IF (to_jsonb(NEW) - ARRAY['recovered_at', 'erased_at', 'response_ciphertext', 'updated_at'])
     IS DISTINCT FROM
     (to_jsonb(OLD) - ARRAY['recovered_at', 'erased_at', 'response_ciphertext', 'updated_at']) THEN
    RAISE EXCEPTION 'command receipt identity is immutable' USING ERRCODE = '55000';
  END IF;

  IF NEW.recovered_at IS DISTINCT FROM OLD.recovered_at THEN
    IF OLD.receipt_type IN ('auth.refresh.v1', 'auth.session_issuance.v1')
       AND OLD.expires_at > clock_timestamp() AND OLD.erased_at IS NULL
       AND OLD.recovered_at IS NULL AND NEW.recovered_at IS NOT NULL
       AND NEW.erased_at IS NULL
       AND NEW.response_ciphertext IS NOT DISTINCT FROM OLD.response_ciphertext THEN
      RETURN NEW;
    END IF;
    RAISE EXCEPTION 'command receipt recovery marker is invalid' USING ERRCODE = '55000';
  END IF;

  IF NEW.response_ciphertext IS DISTINCT FROM OLD.response_ciphertext
     OR NEW.erased_at IS DISTINCT FROM OLD.erased_at THEN
    IF OLD.receipt_type IN ('auth.refresh.v1', 'auth.session_issuance.v1')
       AND OLD.expires_at <= clock_timestamp() AND OLD.erased_at IS NULL
       AND NEW.erased_at IS NOT NULL
       AND NEW.response_ciphertext = decode('00', 'hex')
       AND NEW.recovered_at IS NOT DISTINCT FROM OLD.recovered_at THEN
      RETURN NEW;
    END IF;
    RAISE EXCEPTION 'command receipt erasure marker is invalid' USING ERRCODE = '55000';
  END IF;

  RAISE EXCEPTION 'command receipt update is not an allowed lifecycle transition' USING ERRCODE = '55000';
END;
$command_receipt_guard$;

CREATE TRIGGER command_receipts_mutation_guard
BEFORE UPDATE OR DELETE ON %s
FOR EACH ROW
EXECUTE FUNCTION %s();

CREATE TRIGGER command_receipts_truncate_guard
BEFORE TRUNCATE ON %s
FOR EACH STATEMENT
EXECUTE FUNCTION %s();`, function, table, function, table, function), nil
}

// JudgifyCommandReceiptIndexesDDL returns expression indexes that preserve
// uniqueness for sensitive values stored inside command receipt metadata.
// Ent cannot express these JSON extraction indexes as field indexes, but Atlas
// can include them in the relational desired state.
func JudgifyCommandReceiptIndexesDDL(schema string) (string, error) {
	if schema != "" && !postgresIdentifierPattern.MatchString(schema) {
		return "", errors.New("schema extras: invalid PostgreSQL schema identifier")
	}
	table := qualify(schema, "command_receipts")
	return fmt.Sprintf(`CREATE UNIQUE INDEX command_receipts_refresh_replacement_id_key
ON %s ((result_metadata->>'replacement_token_id'))
WHERE receipt_type = 'auth.refresh.v1' AND result_metadata ? 'replacement_token_id';

CREATE UNIQUE INDEX command_receipts_issuance_session_id_key
ON %s ((result_metadata->>'session_id'))
WHERE receipt_type = 'auth.session_issuance.v1' AND result_metadata ? 'session_id';

CREATE UNIQUE INDEX command_receipts_issuance_refresh_token_id_key
ON %s ((result_metadata->>'refresh_token_id'))
WHERE receipt_type = 'auth.session_issuance.v1' AND result_metadata ? 'refresh_token_id';

CREATE UNIQUE INDEX command_receipts_issuance_trait_offer_id_key
ON %s ((result_metadata->>'trait_offer_id'))
WHERE receipt_type = 'auth.session_issuance.v1' AND result_metadata ? 'trait_offer_id';`, table, table, table, table), nil
}

// PostgreSQLAppendOnlyDDL builds deterministic statement-level guards.
// Statement-level triggers reject UPDATE/DELETE/TRUNCATE even when no row
// matches, and PostgreSQL also invokes UPDATE triggers for an
// INSERT ... ON CONFLICT DO UPDATE path.
func PostgreSQLAppendOnlyDDL(schema, function string, tables ...string) (string, error) {
	if schema != "" && !postgresIdentifierPattern.MatchString(schema) {
		return "", errors.New("schema extras: invalid PostgreSQL schema identifier")
	}
	if !postgresIdentifierPattern.MatchString(function) {
		return "", errors.New("schema extras: invalid PostgreSQL function identifier")
	}
	if len(tables) == 0 {
		return "", errors.New("schema extras: append-only table catalog is empty")
	}

	ordered := append([]string(nil), tables...)
	sort.Strings(ordered)
	for index, table := range ordered {
		if !postgresIdentifierPattern.MatchString(table) || len(table+"_append_only") > 63 {
			return "", fmt.Errorf("schema extras: invalid append-only table identifier %q", table)
		}
		if index > 0 && table == ordered[index-1] {
			return "", fmt.Errorf("schema extras: duplicate append-only table %q", table)
		}
	}

	qualifiedFunction := qualify(schema, function)
	var ddl strings.Builder
	fmt.Fprintf(&ddl, `-- Enforce append-only storage outside Ent.
CREATE FUNCTION %s()
RETURNS trigger
LANGUAGE plpgsql
AS $judgify_append_only$
BEGIN
  RAISE EXCEPTION 'table %% is append-only', TG_TABLE_NAME
    USING ERRCODE = '55000';
  RETURN NULL;
END;
$judgify_append_only$;
`, qualifiedFunction)
	for _, table := range ordered {
		fmt.Fprintf(&ddl, `
CREATE TRIGGER %s
BEFORE UPDATE OR DELETE OR TRUNCATE ON %s
FOR EACH STATEMENT
EXECUTE FUNCTION %s();
`, quoteIdentifier(table+"_append_only"), qualify(schema, table), qualifiedFunction)
	}
	return strings.TrimSpace(ddl.String()), nil
}

func qualify(schema, name string) string {
	if schema == "" {
		return quoteIdentifier(name)
	}
	return quoteIdentifier(schema) + "." + quoteIdentifier(name)
}

func quoteIdentifier(value string) string {
	return `"` + value + `"`
}
