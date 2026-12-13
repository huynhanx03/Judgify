-- Fresh-schema closeout: final schema after the tracked foundation migrations.
-- Modify "authorization_actions" table
ALTER TABLE "authorization_actions" ADD COLUMN "active" boolean NOT NULL DEFAULT true;
-- Modify "authorization_resources" table
ALTER TABLE "authorization_resources" ADD COLUMN "active" boolean NOT NULL DEFAULT true;
-- Modify "contest_announcements" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "contest_announcements" DROP COLUMN "tenant_id";
-- Modify "contest_clarifications" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "contest_clarifications" DROP COLUMN "tenant_id";
-- Modify "contest_content_commands" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "contest_content_commands" DROP COLUMN "tenant_id";
-- Modify "contest_problem_results" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "contest_problem_results" DROP CONSTRAINT "contest_problem_result_acceptance", ADD CONSTRAINT "contest_problem_result_acceptance" CHECK (((score = 0) AND (accepted_elapsed_ms IS NULL)) OR ((score > 0) AND (accepted_elapsed_ms IS NOT NULL))), DROP CONSTRAINT "contest_problem_result_nonzero_ids", ADD CONSTRAINT "contest_problem_result_nonzero_ids" CHECK ((contest_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (user_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (contest_problem_id <> '00000000-0000-0000-0000-000000000000'::uuid)), ADD CONSTRAINT "contest_problem_result_nonnegative" CHECK ((score >= 0) AND (wrong_attempts_before_accept >= 0) AND ((accepted_elapsed_ms IS NULL) OR (accepted_elapsed_ms >= 0))), ADD CONSTRAINT "contest_problem_result_positive_version" CHECK (version >= 1), DROP COLUMN "tenant_id", DROP COLUMN "accepted", DROP COLUMN "best_score", DROP COLUMN "last_accepted_sequence", DROP COLUMN "problem_id", DROP COLUMN "last_scoring_submission_id", ADD COLUMN "score" bigint NOT NULL DEFAULT 0;
-- Modify "contest_rating_results" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "contest_rating_results" DROP COLUMN "tenant_id";
-- Modify "contest_rating_runs" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "contest_rating_runs" DROP COLUMN "tenant_id";
-- Modify "contest_standings" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "contest_standings" ADD CONSTRAINT "contest_standing_nonnegative" CHECK ((score >= 0) AND (penalty_seconds >= 0) AND ((last_accepted_elapsed_ms IS NULL) OR (last_accepted_elapsed_ms >= 0))), ADD CONSTRAINT "contest_standing_nonzero_ids" CHECK ((contest_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (user_id <> '00000000-0000-0000-0000-000000000000'::uuid)), ADD CONSTRAINT "contest_standing_positive_version" CHECK (version >= 1), DROP COLUMN "tenant_id", DROP COLUMN "solved_count", DROP COLUMN "penalty", DROP COLUMN "problem_results", DROP COLUMN "frozen_solved_count", DROP COLUMN "frozen_penalty", DROP COLUMN "frozen_problem_results", DROP COLUMN "frozen_pending_problem_attempts", DROP COLUMN "frozen_pending_attempts", DROP COLUMN "frozen_last_accepted_elapsed_ms", DROP COLUMN "frozen_version", ADD COLUMN "score" bigint NOT NULL DEFAULT 0, ADD COLUMN "penalty_seconds" bigint NOT NULL DEFAULT 0;
-- Create index "conteststanding_contest_id_score_penalty_seconds_last_accepted_" to table: "contest_standings"
CREATE INDEX "conteststanding_contest_id_score_penalty_seconds_last_accepted_" ON "contest_standings" ("contest_id", "score" DESC, "penalty_seconds", "last_accepted_elapsed_ms", "user_id");
-- Modify "contest_user_ratings" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "contest_user_ratings" DROP COLUMN "tenant_id";
-- Drop index "i18n_translations_domain_key_locale_form" from table: "i18n_translations"
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP INDEX "i18n_translations_domain_key_locale_form";
-- Modify "i18n_translations" table
ALTER TABLE "i18n_translations" ALTER COLUMN "domain" TYPE character varying, ALTER COLUMN "key" TYPE character varying, ALTER COLUMN "locale" TYPE character varying, ALTER COLUMN "form" TYPE character varying;
-- Create index "i18ntranslation_domain_key_locale_form" to table: "i18n_translations"
CREATE UNIQUE INDEX "i18ntranslation_domain_key_locale_form" ON "i18n_translations" ("domain", "key", "locale", "form");
-- Drop index "judge_worker_capabilities_activation_proof_identity" from table: "judge_worker_capabilities"
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "activated_judge_capabilities" DROP CONSTRAINT "activated_judge_capabilities_worker_evidence_fkey";
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP INDEX "judge_worker_capabilities_activation_proof_identity";
-- Modify "judge_worker_capabilities" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "judge_worker_capabilities" DROP CONSTRAINT "judge_worker_capability_identifiers", ADD CONSTRAINT "judge_worker_capability_identifiers" CHECK (((run_execution_protocol)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((runtime_key)::text ~ '^[a-z0-9][a-z0-9._-]{0,63}$'::text) AND ((runtime_profile_version)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((compiler_version)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((runtime_bootstrap_version)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((compile_command_id)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((run_command_id)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((manifest_version)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((supervisor_protocol)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((checker_key)::text ~ '^[a-z0-9][a-z0-9._-]{0,63}$'::text) AND ((checker_version)::text ~ '^[a-z0-9][a-z0-9._-]{0,63}$'::text)), DROP COLUMN "judge_spec_protocol", ADD COLUMN "run_execution_protocol" character varying(128) NOT NULL;
-- inventory:allow-destructive Passing evidence is represented by a persisted row; failed probes are never stored.
ALTER TABLE "judge_worker_capabilities" DROP CONSTRAINT "judge_worker_capability_passing_only", DROP COLUMN "passing";
-- Create index "judge_worker_capabilities_activation_proof_identity" to table: "judge_worker_capabilities"
CREATE UNIQUE INDEX "judge_worker_capabilities_activation_proof_identity" ON "judge_worker_capabilities" ("id", "worker_instance_id", "boot_id", "run_execution_protocol", "runtime_key", "runtime_profile_version", "compiler_version", "runtime_bootstrap_version", "compile_command_id", "run_command_id", "image_digest", "manifest_version", "manifest_checksum", "supervisor_protocol", "checker_key", "checker_version", "capability_profile_hash", "checker_implementation_checksum", "smoke_checksum", "golden_checksum");
-- inventory:allow-destructive Fresh-schema closeout replaces the cursor row with a sequence.
CREATE SEQUENCE "realtime_event_sequence" AS bigint;
SELECT setval(
  'realtime_event_sequence',
  GREATEST(
    COALESCE((SELECT last_sequence FROM "realtime_cursor_states" WHERE id = 'global'), 0),
    COALESCE((SELECT MAX(sequence) FROM "realtime_events"), 0),
    1
  ),
  GREATEST(
    COALESCE((SELECT last_sequence FROM "realtime_cursor_states" WHERE id = 'global'), 0),
    COALESCE((SELECT MAX(sequence) FROM "realtime_events"), 0)
  ) > 0
);
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'judgify_api') THEN
    GRANT USAGE, SELECT ON SEQUENCE "realtime_event_sequence" TO judgify_api;
  END IF;
END;
$$;
-- inventory:allow-destructive Fresh-schema closeout removes the replaced cursor-state table.
DROP TABLE "realtime_cursor_states";
-- Rename the registry owner to cover both version and revision records.
ALTER TABLE "content_render_sources" RENAME COLUMN "owner_revision_id" TO "owner_content_id";
ALTER INDEX "contentrendersource_id_owner_revision_id_source_kind_source_che"
  RENAME TO "contentrendersource_id_owner_content_id_source_kind_source_che";
ALTER INDEX "contentrendersource_source_kind_owner_revision_id"
  RENAME TO "contentrendersource_source_kind_owner_content_id";
-- Modify "material_view_dailies" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
DROP TABLE "material_view_dailies";
-- Modify "rating_histories" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "rating_histories" DROP COLUMN "tenant_id";
-- Modify "rating_projection_generations" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "rating_projection_generations" DROP COLUMN "tenant_id";
-- Modify "rating_run_chain_entries" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "rating_run_chain_entries" DROP COLUMN "tenant_id";
-- Modify "rating_run_chains" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "rating_run_chains" DROP COLUMN "tenant_id";
-- Modify "rating_states" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "rating_states" DROP COLUMN "tenant_id";
-- Drop index "roles_key_key" from table: "roles"
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP INDEX "roles_key_key";
-- Modify "roles" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "roles" ADD CONSTRAINT "role_type_closed" CHECK (type = ANY (ARRAY[1, 2, 3])), DROP COLUMN "is_system", ADD COLUMN "type" smallint NOT NULL;
-- Create index "role_type_key" to table: "roles"
CREATE UNIQUE INDEX "role_type_key" ON "roles" ("type", "key");
-- Create index "role_type_status" to table: "roles"
CREATE INDEX "role_type_status" ON "roles" ("type", "status");
-- Modify "solve_reward_cursors" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "solve_reward_cursors" DROP CONSTRAINT "solve_reward_cursor_last_identity", ADD CONSTRAINT "solve_reward_cursor_last_identity" CHECK (((last_applied_version = 0) AND (last_event_id IS NULL) AND (last_event_hash IS NULL)) OR ((last_applied_version > 0) AND (last_event_id IS NOT NULL) AND (last_event_hash IS NOT NULL) AND (octet_length(last_event_hash) = 32) AND (last_event_hash <> decode(repeat('00'::text, 32), 'hex'::text)))), DROP COLUMN "tenant_id", DROP COLUMN "last_transition_id", DROP COLUMN "last_transition_hash", ADD COLUMN "last_event_hash" bytea NULL;
-- Modify "user_difficulty_stats" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "user_difficulty_stats" DROP COLUMN "tenant_id";
-- Modify "user_element_exps" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "user_element_exps" DROP COLUMN "tenant_id";
-- Create index "user_element_exps_ranking_idx" to table: "user_element_exps"
CREATE INDEX "user_element_exps_ranking_idx" ON "user_element_exps" ("element_id", "exp" DESC, "user_id") WHERE (deleted_at IS NULL);
-- Modify "user_stats" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "user_stats" DROP COLUMN "tenant_id";
-- Create index "user_stats_rating_ranking_idx" to table: "user_stats"
CREATE INDEX "user_stats_rating_ranking_idx" ON "user_stats" ("rating" DESC, "user_id") WHERE (deleted_at IS NULL);
-- Create index "user_stats_total_exp_ranking_idx" to table: "user_stats"
CREATE INDEX "user_stats_total_exp_ranking_idx" ON "user_stats" ("total_exp" DESC, "user_id") WHERE (deleted_at IS NULL);
-- Create index "userstats_user_id" to table: "user_stats"
CREATE UNIQUE INDEX "userstats_user_id" ON "user_stats" ("user_id");
-- Modify "user_tag_stats" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "user_tag_stats" DROP COLUMN "tenant_id";
-- Modify "user_traits" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "user_traits" DROP COLUMN "tenant_id";
-- Create "command_receipts" table
CREATE TABLE "command_receipts" (
  "id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "receipt_type" character varying NOT NULL,
  "scope_type" character varying NOT NULL,
  "scope_id" character varying NOT NULL,
  "tenant_id" uuid NULL,
  "idempotency_key" uuid NOT NULL,
  "request_fingerprint" bytea NULL,
  "fingerprint_key_id" character varying NULL,
  "result_payload" jsonb NULL,
  "result_metadata" jsonb NULL,
  "response_ciphertext" bytea NULL,
  "encryption_key_id" character varying NULL,
  "expires_at" timestamptz NULL,
  "recovered_at" timestamptz NULL,
  "erased_at" timestamptz NULL,
  "audit_id" uuid NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "command_receipt_audit_type" CHECK ((((receipt_type)::text = 'operation.control.v1'::text) AND (audit_id IS NOT NULL)) OR (((receipt_type)::text <> 'operation.control.v1'::text) AND (audit_id IS NULL))),
  CONSTRAINT "command_receipt_ciphertext_size" CHECK ((response_ciphertext IS NULL) OR (octet_length(response_ciphertext) > 0)),
  CONSTRAINT "command_receipt_encryption_key" CHECK ((encryption_key_id IS NULL) OR (length((encryption_key_id)::text) > 0)),
  CONSTRAINT "command_receipt_expiry_policy" CHECK ((((receipt_type)::text = ANY ((ARRAY['operation.control.v1'::character varying, 'material.command.v1'::character varying, 'cultivation.ranking.refresh.v1'::character varying, 'contest.lifecycle.v1'::character varying, 'contest.registration.v1'::character varying])::text[])) AND (expires_at IS NULL)) OR (((receipt_type)::text <> ALL ((ARRAY['operation.control.v1'::character varying, 'material.command.v1'::character varying, 'cultivation.ranking.refresh.v1'::character varying, 'contest.lifecycle.v1'::character varying, 'contest.registration.v1'::character varying])::text[])) AND (expires_at IS NOT NULL))),
  CONSTRAINT "command_receipt_fingerprint_key" CHECK ((fingerprint_key_id IS NULL) OR (request_fingerprint IS NOT NULL)),
  CONSTRAINT "command_receipt_fingerprint_size" CHECK ((request_fingerprint IS NULL) OR (octet_length(request_fingerprint) = 32)),
  CONSTRAINT "command_receipt_issuance_metadata" CHECK (((receipt_type)::text <> ALL ((ARRAY['auth.refresh.v1'::character varying, 'auth.session_issuance.v1'::character varying])::text[])) OR ((result_metadata IS NOT NULL) AND (jsonb_typeof(result_metadata) = 'object'::text))),
  CONSTRAINT "command_receipt_metadata_shape" CHECK ((result_metadata IS NULL) OR (jsonb_typeof(result_metadata) = 'object'::text)),
  CONSTRAINT "command_receipt_payload_shape" CHECK ((result_payload IS NULL) OR (jsonb_typeof(result_payload) = 'object'::text)),
  CONSTRAINT "command_receipt_result_shape" CHECK (((result_payload IS NOT NULL) AND (response_ciphertext IS NULL) AND (encryption_key_id IS NULL)) OR ((result_payload IS NULL) AND (response_ciphertext IS NOT NULL) AND (encryption_key_id IS NOT NULL))),
  CONSTRAINT "command_receipt_sensitive_result" CHECK ((((receipt_type)::text = ANY ((ARRAY['auth.refresh.v1'::character varying, 'auth.session_issuance.v1'::character varying])::text[])) AND (response_ciphertext IS NOT NULL)) OR (((receipt_type)::text <> ALL ((ARRAY['auth.refresh.v1'::character varying, 'auth.session_issuance.v1'::character varying])::text[])) AND (result_payload IS NOT NULL))),
  CONSTRAINT "command_receipt_type_closed" CHECK ((receipt_type)::text = ANY ((ARRAY['auth.refresh.v1'::character varying, 'auth.session_issuance.v1'::character varying, 'auth.session_command.v1'::character varying, 'auth.recovery_contact.v1'::character varying, 'operation.control.v1'::character varying, 'material.command.v1'::character varying, 'cultivation.ranking.refresh.v1'::character varying, 'contest.lifecycle.v1'::character varying, 'contest.registration.v1'::character varying])::text[]))
);
-- Create index "command_receipts_audit_id_key" to table: "command_receipts"
CREATE UNIQUE INDEX "command_receipts_audit_id_key" ON "command_receipts" ("audit_id") WHERE (audit_id IS NOT NULL);
-- Create index "command_receipts_expiry" to table: "command_receipts"
CREATE INDEX "command_receipts_expiry" ON "command_receipts" ("receipt_type", "expires_at", "id") WHERE (expires_at IS NOT NULL);
-- Create index "command_receipts_scope_key" to table: "command_receipts"
CREATE UNIQUE INDEX "command_receipts_scope_key" ON "command_receipts" ("receipt_type", "scope_type", "scope_id", "idempotency_key");
-- Create "mq_inbox" table
CREATE TABLE "mq_inbox" (
  "id" bigint NOT NULL GENERATED BY DEFAULT AS IDENTITY,
  "consumer" character varying NOT NULL,
  "message_id" character varying NOT NULL,
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY ("id")
);
-- Create index "solverewardinbox_consumer_message_id" to table: "mq_inbox"
CREATE UNIQUE INDEX "solverewardinbox_consumer_message_id" ON "mq_inbox" ("consumer", "message_id");
-- Create index "solverewardinbox_created_at" to table: "mq_inbox"
CREATE INDEX "solverewardinbox_created_at" ON "mq_inbox" ("created_at");
-- Modify "activated_judge_capabilities" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "activated_judge_capabilities" DROP CONSTRAINT "activated_judge_capability_identifiers", ADD CONSTRAINT "activated_judge_capability_identifiers" CHECK (((release_id)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((run_execution_protocol)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((runtime_key)::text ~ '^[a-z0-9][a-z0-9._-]{0,63}$'::text) AND ((runtime_profile_version)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((compiler_version)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((runtime_bootstrap_version)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((compile_command_id)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((run_command_id)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((manifest_version)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((supervisor_protocol)::text ~ '^[a-z0-9][a-z0-9._-]{0,127}$'::text) AND ((checker_key)::text ~ '^[a-z0-9][a-z0-9._-]{0,63}$'::text) AND ((checker_version)::text ~ '^[a-z0-9][a-z0-9._-]{0,63}$'::text)), DROP COLUMN "judge_spec_protocol", ADD COLUMN "run_execution_protocol" character varying(128) NOT NULL, ADD CONSTRAINT "activated_judge_capabilities_worker_evidence_fkey" FOREIGN KEY ("proof_evidence_id", "proof_worker_instance_id", "proof_boot_id", "run_execution_protocol", "runtime_key", "runtime_profile_version", "compiler_version", "runtime_bootstrap_version", "compile_command_id", "run_command_id", "image_digest", "manifest_version", "manifest_checksum", "supervisor_protocol", "checker_key", "checker_version", "capability_profile_hash", "checker_implementation_checksum", "smoke_checksum", "golden_checksum") REFERENCES "judge_worker_capabilities" ("id", "worker_instance_id", "boot_id", "run_execution_protocol", "runtime_key", "runtime_profile_version", "compiler_version", "runtime_bootstrap_version", "compile_command_id", "run_command_id", "image_digest", "manifest_version", "manifest_checksum", "supervisor_protocol", "checker_key", "checker_version", "capability_profile_hash", "checker_implementation_checksum", "smoke_checksum", "golden_checksum") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create "status" table
CREATE TABLE "status" (
  "id" bigint NOT NULL GENERATED BY DEFAULT AS IDENTITY,
  "name" character varying NOT NULL,
  "description" character varying NOT NULL,
  PRIMARY KEY ("id")
);
-- Create index "status_description" to table: "status"
CREATE UNIQUE INDEX "status_description" ON "status" ("description");
-- Create index "status_name" to table: "status"
CREATE UNIQUE INDEX "status_name" ON "status" ("name");
-- Modify "attribute_definitions" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "attribute_definitions" DROP CONSTRAINT "attribute_definition_status_closed", ADD CONSTRAINT "attribute_definition_status_closed" CHECK (status_id = ANY (ARRAY[(40)::bigint, (41)::bigint])), ADD CONSTRAINT "attribute_definition_data_type_closed" CHECK ((data_type)::text = ANY ((ARRAY['string'::character varying, 'number'::character varying, 'boolean'::character varying, 'date'::character varying])::text[])), ADD CONSTRAINT "attribute_definition_visibility_closed" CHECK ((visibility)::text = ANY ((ARRAY['public'::character varying, 'private'::character varying, 'admin'::character varying])::text[])), DROP COLUMN "tenant_id", DROP COLUMN "key", DROP COLUMN "required_on_onboarding", DROP COLUMN "status", DROP COLUMN "draft_revision_id", DROP COLUMN "active_revision_id", ADD COLUMN "required" boolean NOT NULL DEFAULT false, ADD COLUMN "data_type" character varying NOT NULL, ADD COLUMN "label" character varying NOT NULL, ADD COLUMN "description" character varying NULL, ADD COLUMN "visibility" character varying NOT NULL, ADD COLUMN "user_editable" boolean NOT NULL DEFAULT false, ADD COLUMN "display_order" bigint NOT NULL DEFAULT 0, ADD COLUMN "validation" jsonb NOT NULL, ADD COLUMN "status_id" bigint NOT NULL DEFAULT 40, ADD CONSTRAINT "attribute_definitions_status_attribute_definitions" FOREIGN KEY ("status_id") REFERENCES "status" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create index "attribute_definition_status_order_label_id_idx" to table: "attribute_definitions"
CREATE INDEX "attribute_definition_status_order_label_id_idx" ON "attribute_definitions" ("status_id", "display_order", "label", "id");
-- Modify "user_attribute_values" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "user_attribute_values" DROP COLUMN "tenant_id", DROP COLUMN "source_value_version", DROP COLUMN "value";
ALTER TABLE "user_attribute_values" RENAME COLUMN "canonical_value" TO "value";
-- inventory:allow-destructive Fresh-schema closeout removes obsolete attribute revision ownership.
ALTER TABLE "user_attribute_values" DROP COLUMN "definition_revision_id", DROP COLUMN "source_revision_id";
-- Create index "userattributevalue_user_id_attribute_id" to table: "user_attribute_values"
CREATE UNIQUE INDEX "userattributevalue_user_id_attribute_id" ON "user_attribute_values" ("user_id", "attribute_id") WHERE (deleted_at IS NULL);
-- Create "organizations" table
CREATE TABLE "organizations" (
  "id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "type" character varying NOT NULL DEFAULT 'tenant',
  "name" character varying NOT NULL,
  "slug" character varying NOT NULL,
  "status" character varying NOT NULL DEFAULT 'active',
  "name_changed_at" timestamptz NULL,
  "parent_tenant_id" uuid NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "organizations_organizations_teams" FOREIGN KEY ("parent_tenant_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE RESTRICT,
  CONSTRAINT "organization_name_nonempty" CHECK (length(btrim((name)::text)) > 0),
  CONSTRAINT "organization_parent_matches_type" CHECK ((((type)::text = 'tenant'::text) AND (parent_tenant_id IS NULL)) OR (((type)::text = 'team'::text) AND (parent_tenant_id IS NOT NULL))),
  CONSTRAINT "organization_rename_not_future" CHECK ((name_changed_at IS NULL) OR (name_changed_at <= CURRENT_TIMESTAMP)),
  CONSTRAINT "organization_slug_nonempty" CHECK (length(btrim((slug)::text)) > 0),
  CONSTRAINT "organization_type_closed" CHECK ((type)::text = ANY ((ARRAY['tenant'::character varying, 'team'::character varying])::text[]))
);
-- Create index "organization_team_parent_slug" to table: "organizations"
CREATE UNIQUE INDEX "organization_team_parent_slug" ON "organizations" ("parent_tenant_id", "slug") WHERE ((type)::text = 'team'::text);
-- Create index "organization_tenant_slug" to table: "organizations"
CREATE UNIQUE INDEX "organization_tenant_slug" ON "organizations" ("slug") WHERE ((type)::text = 'tenant'::text);
-- Create index "organization_type_status" to table: "organizations"
CREATE INDEX "organization_type_status" ON "organizations" ("type", "status");
-- Modify "audit_logs" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "audit_logs" DROP CONSTRAINT "audit_logs_tenants_audit_logs", ADD CONSTRAINT "audit_logs_organizations_audit_logs" FOREIGN KEY ("tenant_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE RESTRICT;
-- Modify "user_recovery_contacts" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "user_recovery_contacts" DROP CONSTRAINT "recovery_contact_purpose_closed", ADD CONSTRAINT "recovery_contact_purpose_closed" CHECK ((purpose)::text = ANY ((ARRAY['registration'::character varying, 'replacement'::character varying, 'oauth_link'::character varying])::text[]));
-- Modify "users" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "users" DROP CONSTRAINT "user_profile_visibility_closed", DROP CONSTRAINT "user_profile_visibility_version_positive", DROP CONSTRAINT "user_suspension_state", DROP CONSTRAINT "user_status_closed", ADD CONSTRAINT "user_status_closed" CHECK ((status_id >= 30) AND (status_id <= 33)), DROP COLUMN "status", DROP COLUMN "profile_visibility", DROP COLUMN "profile_visibility_version", DROP COLUMN "profile_visibility_updated_at", DROP COLUMN "suspended_at", DROP COLUMN "suspension_reason", ADD COLUMN "profile_public" boolean NOT NULL DEFAULT false, ADD COLUMN "status_id" bigint NOT NULL DEFAULT 31, ADD CONSTRAINT "users_status_users" FOREIGN KEY ("status_id") REFERENCES "status" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create index "user_status_id_id" to table: "users"
CREATE INDEX "user_status_id_id" ON "users" ("status_id", "id");
-- Create "auth_challenges" table
CREATE TABLE "auth_challenges" (
  "id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "purpose" character varying NOT NULL,
  "status" character varying NOT NULL DEFAULT 'pending',
  "proof_format" character varying NULL,
  "login_method" character varying NULL,
  "contact_action" character varying NULL,
  "credential_generation" bigint NULL,
  "user_security_version" bigint NULL,
  "request_or_ticket_id" uuid NULL,
  "pre_session_id" uuid NULL,
  "idempotency_key" uuid NULL,
  "request_fingerprint" bytea NULL,
  "user_agent" character varying NULL,
  "ip_hash" bytea NULL,
  "contact_version" bigint NULL,
  "hash_key_id" character varying NULL,
  "token_hash" bytea NULL,
  "attempt_count" bigint NOT NULL DEFAULT 0,
  "expires_at" timestamptz NOT NULL,
  "consumed_at" timestamptz NULL,
  "superseded_at" timestamptz NULL,
  "expired_at" timestamptz NULL,
  "exhausted_at" timestamptz NULL,
  "last_attempt_at" timestamptz NULL,
  "credential_id" uuid NULL,
  "user_id" uuid NULL,
  "contact_id" uuid NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "auth_challenges_credentials_auth_challenges" FOREIGN KEY ("credential_id") REFERENCES "credentials" ("id") ON UPDATE NO ACTION ON DELETE SET NULL,
  CONSTRAINT "auth_challenges_user_recovery_contacts_auth_challenges" FOREIGN KEY ("contact_id") REFERENCES "user_recovery_contacts" ("id") ON UPDATE NO ACTION ON DELETE SET NULL,
  CONSTRAINT "auth_challenges_users_auth_challenges" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE SET NULL,
  CONSTRAINT "auth_challenge_attempt_limit" CHECK ((attempt_count >= 0) AND (attempt_count <= 5)),
  CONSTRAINT "auth_challenge_ip_hash_shape" CHECK ((ip_hash IS NULL) OR (octet_length(ip_hash) = ANY (ARRAY[0, 32]))),
  CONSTRAINT "auth_challenge_proof_shape" CHECK ((((purpose)::text = 'mfa_login'::text) AND (user_id IS NOT NULL) AND (credential_id IS NOT NULL) AND (credential_generation IS NOT NULL) AND (credential_generation > 0) AND (user_security_version IS NOT NULL) AND (user_security_version > 0) AND (login_method IS NOT NULL) AND (pre_session_id IS NOT NULL) AND (idempotency_key IS NOT NULL) AND (request_fingerprint IS NOT NULL) AND ((octet_length(request_fingerprint) >= 1) AND (octet_length(request_fingerprint) <= 16384)) AND (user_agent IS NOT NULL) AND (contact_id IS NULL) AND (contact_version IS NULL) AND (contact_action IS NULL) AND (hash_key_id IS NULL) AND (token_hash IS NULL) AND ((((login_method)::text = 'password'::text) AND (request_or_ticket_id IS NULL)) OR (((login_method)::text = 'oauth'::text) AND (request_or_ticket_id IS NOT NULL))) AND ((proof_format IS NULL) OR ((proof_format)::text = ANY ((ARRAY['totp'::character varying, 'recovery_code'::character varying])::text[])))) OR (((purpose)::text = 'password_reset'::text) AND (user_id IS NOT NULL) AND (contact_id IS NOT NULL) AND (contact_version IS NOT NULL) AND (contact_version > 0) AND (user_security_version IS NOT NULL) AND (user_security_version > 0) AND (proof_format IS NOT NULL) AND ((proof_format)::text = ANY ((ARRAY['link'::character varying, 'email_code'::character varying])::text[])) AND (hash_key_id IS NOT NULL) AND ((length((hash_key_id)::text) >= 1) AND (length((hash_key_id)::text) <= 128)) AND (token_hash IS NOT NULL) AND (octet_length(token_hash) = 32) AND (credential_id IS NULL) AND (credential_generation IS NULL) AND (login_method IS NULL) AND (request_or_ticket_id IS NULL) AND (pre_session_id IS NULL) AND (idempotency_key IS NULL) AND (request_fingerprint IS NULL) AND (user_agent IS NULL) AND (ip_hash IS NULL) AND (contact_action IS NULL)) OR (((purpose)::text = 'recovery_contact_verification'::text) AND (user_id IS NULL) AND (contact_id IS NOT NULL) AND (contact_version IS NOT NULL) AND (contact_version > 0) AND (contact_action IS NOT NULL) AND ((contact_action)::text = ANY ((ARRAY['registration'::character varying, 'replacement'::character varying])::text[])) AND (proof_format IS NOT NULL) AND ((proof_format)::text = ANY ((ARRAY['link'::character varying, 'email_code'::character varying])::text[])) AND (hash_key_id IS NOT NULL) AND ((length((hash_key_id)::text) >= 1) AND (length((hash_key_id)::text) <= 128)) AND (token_hash IS NOT NULL) AND (octet_length(token_hash) = 32) AND (credential_id IS NULL) AND (credential_generation IS NULL) AND (user_security_version IS NULL) AND (login_method IS NULL) AND (request_or_ticket_id IS NULL) AND (pre_session_id IS NULL) AND (idempotency_key IS NULL) AND (request_fingerprint IS NULL) AND (user_agent IS NULL) AND (ip_hash IS NULL))),
  CONSTRAINT "auth_challenge_purpose_closed" CHECK ((purpose)::text = ANY ((ARRAY['mfa_login'::character varying, 'password_reset'::character varying, 'recovery_contact_verification'::character varying])::text[])),
  CONSTRAINT "auth_challenge_state_shape" CHECK ((((status)::text = 'pending'::text) AND (consumed_at IS NULL) AND (superseded_at IS NULL) AND (expired_at IS NULL) AND (exhausted_at IS NULL)) OR (((status)::text = 'consumed'::text) AND (consumed_at IS NOT NULL) AND (superseded_at IS NULL) AND (expired_at IS NULL) AND (exhausted_at IS NULL)) OR (((status)::text = 'superseded'::text) AND (consumed_at IS NULL) AND (superseded_at IS NOT NULL) AND (expired_at IS NULL) AND (exhausted_at IS NULL)) OR (((status)::text = 'expired'::text) AND (consumed_at IS NULL) AND (superseded_at IS NULL) AND (expired_at IS NOT NULL) AND (exhausted_at IS NULL)) OR (((status)::text = 'exhausted'::text) AND (consumed_at IS NULL) AND (superseded_at IS NULL) AND (expired_at IS NULL) AND (exhausted_at IS NOT NULL))),
  CONSTRAINT "auth_challenge_status_closed" CHECK ((status)::text = ANY ((ARRAY['pending'::character varying, 'consumed'::character varying, 'superseded'::character varying, 'expired'::character varying, 'exhausted'::character varying])::text[]))
);
-- Create index "authchallenge_contact_id_contact_version_purpose_status_created" to table: "auth_challenges"
CREATE INDEX "authchallenge_contact_id_contact_version_purpose_status_created" ON "auth_challenges" ("contact_id", "contact_version", "purpose", "status", "created_at");
-- Create index "authchallenge_credential_id_credential_generation_status_expire" to table: "auth_challenges"
CREATE INDEX "authchallenge_credential_id_credential_generation_status_expire" ON "auth_challenges" ("credential_id", "credential_generation", "status", "expires_at");
-- Create index "authchallenge_hash_key_id_token_hash" to table: "auth_challenges"
CREATE UNIQUE INDEX "authchallenge_hash_key_id_token_hash" ON "auth_challenges" ("hash_key_id", "token_hash") WHERE (token_hash IS NOT NULL);
-- Create index "authchallenge_request_or_ticket_id_idempotency_key" to table: "auth_challenges"
CREATE UNIQUE INDEX "authchallenge_request_or_ticket_id_idempotency_key" ON "auth_challenges" ("request_or_ticket_id", "idempotency_key") WHERE (((purpose)::text = 'mfa_login'::text) AND ((login_method)::text = 'oauth'::text));
-- Create index "authchallenge_status_expires_at" to table: "auth_challenges"
CREATE INDEX "authchallenge_status_expires_at" ON "auth_challenges" ("status", "expires_at");
-- Create index "authchallenge_user_id_pre_session_id_idempotency_key" to table: "auth_challenges"
CREATE UNIQUE INDEX "authchallenge_user_id_pre_session_id_idempotency_key" ON "auth_challenges" ("user_id", "pre_session_id", "idempotency_key") WHERE (((purpose)::text = 'mfa_login'::text) AND ((login_method)::text = 'password'::text));
-- Create index "authchallenge_user_id_purpose_status_created_at" to table: "auth_challenges"
CREATE INDEX "authchallenge_user_id_purpose_status_created_at" ON "auth_challenges" ("user_id", "purpose", "status", "created_at");
-- Modify "contests" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "contests" DROP CONSTRAINT "contest_freeze_window", DROP CONSTRAINT "contest_lifecycle_timestamps", ADD CONSTRAINT "contest_lifecycle_timestamps" CHECK (((status_id = 50) AND (published_at IS NULL) AND (started_at IS NULL) AND (ended_at IS NULL) AND (cancelled_at IS NULL)) OR ((status_id = 51) AND (published_at IS NOT NULL) AND (started_at IS NULL) AND (ended_at IS NULL) AND (cancelled_at IS NULL)) OR ((status_id = 52) AND (published_at IS NOT NULL) AND (started_at IS NOT NULL) AND (ended_at IS NULL) AND (cancelled_at IS NULL)) OR ((status_id = 53) AND (published_at IS NOT NULL) AND (started_at IS NOT NULL) AND (ended_at IS NOT NULL) AND (cancelled_at IS NULL)) OR ((status_id = 54) AND (cancelled_at IS NOT NULL) AND (ended_at IS NULL))), DROP CONSTRAINT "contest_rating_algorithm", ADD CONSTRAINT "contest_rating_algorithm" CHECK ((rating_algorithm_version)::text = ANY ((ARRAY['expected-rank-v1'::character varying, 'expected-score-v2'::character varying])::text[])), DROP CONSTRAINT "contest_rating_completion", ADD CONSTRAINT "contest_rating_completion" CHECK ((rating_completed_at IS NULL) OR (rated AND (status_id = 53) AND (ended_at IS NOT NULL) AND (rating_completed_at >= ended_at))), DROP CONSTRAINT "contest_registration_policy", ADD CONSTRAINT "contest_registration_policy" CHECK ((status_id = ANY (ARRAY[(50)::bigint, (54)::bigint])) OR ((((registration_mode)::text = 'registered'::text) AND (registration_opens_at IS NOT NULL) AND (registration_closes_at IS NOT NULL) AND (registration_opens_at <= registration_closes_at) AND (registration_closes_at <= start_time)) OR (((registration_mode)::text = 'open'::text) AND (registration_opens_at IS NULL) AND (registration_closes_at IS NULL)))), ADD CONSTRAINT "contest_status_closed" CHECK (status_id = ANY (ARRAY[(50)::bigint, (51)::bigint, (52)::bigint, (53)::bigint, (54)::bigint])), DROP COLUMN "status", DROP COLUMN "freeze_standings_at", ALTER COLUMN "rating_algorithm_version" SET DEFAULT 'expected-score-v2', ADD COLUMN "status_id" bigint NOT NULL DEFAULT 50, ADD CONSTRAINT "contests_status_contests" FOREIGN KEY ("status_id") REFERENCES "status" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create index "contest_status_id" to table: "contests"
CREATE INDEX "contest_status_id" ON "contests" ("status_id");
-- Create index "contest_status_id_rated_rating_completed_at_end_time_id" to table: "contests"
CREATE INDEX "contest_status_id_rated_rating_completed_at_end_time_id" ON "contests" ("status_id", "rated", "rating_completed_at", "end_time", "id");
-- Create index "contest_status_id_rating_completed_at_end_time_id" to table: "contests"
CREATE INDEX "contest_status_id_rating_completed_at_end_time_id" ON "contests" ("status_id", "rating_completed_at", "end_time", "id");
-- Create index "contest_status_id_start_time_id" to table: "contests"
CREATE INDEX "contest_status_id_start_time_id" ON "contests" ("status_id", "start_time", "id");
-- Drop index "contestcontentrevision_owner_type_owner_id_content_kind_revisio" from table: "contest_content_revisions"
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP INDEX "contestcontentrevision_owner_type_owner_id_content_kind_revisio";
-- Drop index "contestcontentrevision_owner_type_owner_id_created_at_id" from table: "contest_content_revisions"
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP INDEX "contestcontentrevision_owner_type_owner_id_created_at_id";
-- Modify "contest_content_revisions" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "contest_content_revisions" DROP CONSTRAINT "contest_content_revision_nonzero_identity", ADD CONSTRAINT "contest_content_revision_nonzero_identity" CHECK ((id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (owner_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (contest_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (author_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (render_source_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (render_artifact_id <> '00000000-0000-0000-0000-000000000000'::uuid)), DROP COLUMN "tenant_id", ADD COLUMN "contest_id" uuid NOT NULL, ADD CONSTRAINT "contest_content_revisions_contests_content_revisions" FOREIGN KEY ("contest_id") REFERENCES "contests" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create index "contestcontentrevision_contest_id_owner_type_owner_id_content_k" to table: "contest_content_revisions"
CREATE UNIQUE INDEX "contestcontentrevision_contest_id_owner_type_owner_id_content_k" ON "contest_content_revisions" ("contest_id", "owner_type", "owner_id", "content_kind", "revision_number");
-- Create index "contestcontentrevision_contest_id_owner_type_owner_id_created_a" to table: "contest_content_revisions"
CREATE INDEX "contestcontentrevision_contest_id_owner_type_owner_id_created_a" ON "contest_content_revisions" ("contest_id", "owner_type", "owner_id", "created_at", "id");
-- Modify "problems" table
-- inventory:allow-destructive Fresh-schema closeout removes obsolete revision mappings.
ALTER TABLE "problem_revisions" DROP CONSTRAINT "problem_revisions_element_mapping_owner_fkey", DROP CONSTRAINT "problem_revisions_tag_mapping_owner_fkey";
-- inventory:allow-destructive Fresh-schema closeout removes obsolete problem mapping indexes.
DROP INDEX "problem_id_element_mapping_id";
-- inventory:allow-destructive Fresh-schema closeout removes obsolete problem mapping indexes.
DROP INDEX "problem_id_tag_mapping_id";
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "problems" DROP CONSTRAINT "problem_draft_selection_complete", DROP CONSTRAINT "problem_lifecycle_closed", DROP CONSTRAINT "problem_lifecycle_selection", DROP CONSTRAINT "problem_nonnegative_counts", DROP CONSTRAINT "problem_nonzero_mapping_identities", DROP CONSTRAINT "problem_public_visibility_matches_lifecycle", DROP CONSTRAINT "problem_published_selection_complete", DROP CONSTRAINT "problem_slug_bound", ADD CONSTRAINT "problem_published_content_complete" CHECK ((status_id <> 1) OR ((test_package_sha256 IS NOT NULL) AND (test_count > 0) AND (render_artifact_id IS NOT NULL))), ADD CONSTRAINT "problem_status_closed" CHECK (status_id = ANY (ARRAY[(1)::bigint, (2)::bigint])), ADD CONSTRAINT "problem_test_package_identity" CHECK (((test_package_sha256 IS NULL) AND (test_count = 0)) OR ((octet_length(test_package_sha256) = 32) AND (test_count > 0))), DROP COLUMN "deleted_at", DROP COLUMN "deleted_by", DROP COLUMN "slug", DROP COLUMN "lifecycle", DROP COLUMN "tag_mapping_id", DROP COLUMN "element_mapping_id", DROP COLUMN "draft_revision_id", DROP COLUMN "draft_render_source_id", DROP COLUMN "draft_render_source_kind", DROP COLUMN "draft_render_source_checksum", DROP COLUMN "draft_render_artifact_id", DROP COLUMN "published_revision_id", DROP COLUMN "published_render_source_id", DROP COLUMN "published_render_source_kind", DROP COLUMN "published_render_source_checksum", DROP COLUMN "published_render_artifact_id", DROP COLUMN "published_at", DROP COLUMN "archived_at", DROP COLUMN "time_limit_ms", ALTER COLUMN "memory_limit_kb" DROP DEFAULT, DROP COLUMN "is_published", DROP COLUMN "submission_count", DROP COLUMN "accepted_count", ADD COLUMN "cpu_time_limit_ms" bigint NOT NULL, ADD COLUMN "wall_time_limit_ms" bigint NOT NULL, ADD COLUMN "output_limit_bytes" bigint NOT NULL, ADD COLUMN "process_limit" bigint NOT NULL, ADD COLUMN "checker_key" character varying NOT NULL DEFAULT 'exact', ADD COLUMN "checker_version" character varying NOT NULL DEFAULT 'v1', ADD COLUMN "checker_config" jsonb NOT NULL, ADD COLUMN "allowed_runtime_keys" jsonb NOT NULL, ADD COLUMN "test_package_sha256" bytea NULL, ADD COLUMN "test_count" bigint NOT NULL DEFAULT 0, ADD COLUMN "render_artifact_id" uuid NULL, ADD COLUMN "status_id" bigint NOT NULL, ADD CONSTRAINT "problems_render_artifact_fkey" FOREIGN KEY ("render_artifact_id") REFERENCES "content_render_artifacts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "problems_status_problems" FOREIGN KEY ("status_id") REFERENCES "status" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create index "problem_author_id_status_id_created_at_id" to table: "problems"
CREATE INDEX "problem_author_id_status_id_created_at_id" ON "problems" ("author_id", "status_id", "created_at", "id");
-- Create index "problem_status_id_created_at_id" to table: "problems"
CREATE INDEX "problem_status_id_created_at_id" ON "problems" ("status_id", "created_at", "id");
-- Create "problem_versions" table
CREATE TABLE "problem_versions" (
  "id" uuid NOT NULL,
  "version" bigint NOT NULL,
  "snapshot" jsonb NOT NULL,
  "snapshot_checksum" bytea NOT NULL,
  "created_by" uuid NOT NULL,
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "problem_id" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "problem_versions_problems_versions" FOREIGN KEY ("problem_id") REFERENCES "problems" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION
);
-- Create index "problemversion_id_problem_id" to table: "problem_versions"
CREATE UNIQUE INDEX "problemversion_id_problem_id" ON "problem_versions" ("id", "problem_id");
-- Create index "problemversion_problem_id_version" to table: "problem_versions"
CREATE UNIQUE INDEX "problemversion_problem_id_version" ON "problem_versions" ("problem_id", "version");
-- Modify "contest_problems" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "contest_problems" DROP CONSTRAINT "contest_problem_snapshot_checksum", DROP CONSTRAINT "contest_problems_problems_contest_problem_snapshots", DROP CONSTRAINT "contest_problems_testset_owner_fkey", DROP CONSTRAINT "contest_problems_testset_revisions_contest_problem_snapshots", DROP CONSTRAINT "contest_problem_json_bounds", ADD CONSTRAINT "contest_problem_json_bounds" CHECK ((jsonb_typeof(penalty_policy) = 'object'::text) AND (octet_length((penalty_policy)::text) <= 4096) AND ((snapshot_checksum IS NULL) OR ((jsonb_typeof(checker_config) = 'object'::text) AND (octet_length((checker_config)::text) <= 4096) AND (jsonb_typeof(allowed_runtime_keys) = 'array'::text) AND ((jsonb_array_length(allowed_runtime_keys) >= 1) AND (jsonb_array_length(allowed_runtime_keys) <= 32)) AND (jsonb_typeof(problem_snapshot) = 'object'::text) AND (octet_length((problem_snapshot)::text) <= 524288)))), ADD CONSTRAINT "contest_problem_snapshot_state" CHECK (((problem_version_id IS NULL) AND (testset_revision_id IS NULL) AND (problem_snapshot IS NULL) AND (checker_key IS NULL) AND (checker_version IS NULL) AND (checker_config IS NULL) AND (allowed_runtime_keys IS NULL) AND (snapshot_checksum IS NULL)) OR ((problem_version_id IS NOT NULL) AND (testset_revision_id IS NOT NULL) AND (problem_snapshot IS NOT NULL) AND (checker_key IS NOT NULL) AND ((checker_key)::text <> ''::text) AND (checker_version IS NOT NULL) AND ((checker_version)::text <> ''::text) AND (checker_config IS NOT NULL) AND (allowed_runtime_keys IS NOT NULL) AND (octet_length(snapshot_checksum) = 32) AND (snapshot_checksum <> decode(repeat('00'::text, 32), 'hex'::text)))), DROP COLUMN "tenant_id", ALTER COLUMN "checker_key" DROP NOT NULL, ALTER COLUMN "checker_version" DROP NOT NULL, ALTER COLUMN "checker_config" DROP NOT NULL, ALTER COLUMN "allowed_runtime_keys" DROP NOT NULL, ALTER COLUMN "snapshot_checksum" DROP NOT NULL, DROP COLUMN "problem_revision_id", ALTER COLUMN "testset_revision_id" DROP NOT NULL, ADD COLUMN "updated_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP, ADD COLUMN "problem_version_id" uuid NULL, ADD COLUMN "problem_snapshot" jsonb NULL, ADD CONSTRAINT "contest_problems_problem_version_owner_fkey" FOREIGN KEY ("problem_version_id", "problem_id") REFERENCES "problem_versions" ("id", "problem_id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "contest_problems_problems_contest_memberships" FOREIGN KEY ("problem_id") REFERENCES "problems" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create index "contestproblem_problem_version_id_problem_id" to table: "contest_problems"
CREATE INDEX "contestproblem_problem_version_id_problem_id" ON "contest_problems" ("problem_version_id", "problem_id");
-- Modify "contest_registrations" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "contest_registrations" DROP CONSTRAINT "contest_registration_state_complete", ADD CONSTRAINT "contest_registration_state_complete" CHECK (((status_id = 60) AND (registered_at IS NOT NULL) AND (withdrawn_at IS NULL) AND (banned_at IS NULL)) OR ((status_id = 61) AND (registered_at IS NOT NULL) AND (withdrawn_at IS NOT NULL) AND (banned_at IS NULL)) OR ((status_id = 62) AND (banned_at IS NOT NULL))), DROP CONSTRAINT "contest_registration_withdrawal_has_no_submissions", ADD CONSTRAINT "contest_registration_withdrawal_has_no_submissions" CHECK ((status_id <> 61) OR (official_submission_count = 0)), ADD CONSTRAINT "contest_registration_status_closed" CHECK (status_id = ANY (ARRAY[(60)::bigint, (61)::bigint, (62)::bigint])), DROP COLUMN "tenant_id", DROP COLUMN "status", ADD COLUMN "status_id" bigint NOT NULL DEFAULT 60, ADD CONSTRAINT "contest_registrations_status_contest_registrations" FOREIGN KEY ("status_id") REFERENCES "status" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create index "contestregistration_contest_id_status_id_id" to table: "contest_registrations"
CREATE INDEX "contestregistration_contest_id_status_id_id" ON "contest_registrations" ("contest_id", "status_id", "id");
-- Modify "submissions" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "submissions" DROP CONSTRAINT "submission_active_judgement_complete", DROP CONSTRAINT "submission_generation_and_version_bounds", DROP CONSTRAINT "submission_generation_timestamps_ordered", DROP CONSTRAINT "submission_latest_generation_state", DROP CONSTRAINT "submission_source_and_request_hashes", DROP CONSTRAINT "submission_status_closed", DROP CONSTRAINT "submission_verdict_complete", DROP CONSTRAINT "submission_nonzero_durable_identity", ADD CONSTRAINT "submission_nonzero_durable_identity" CHECK ((id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (user_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (problem_id <> '00000000-0000-0000-0000-000000000000'::uuid)), ADD CONSTRAINT "submission_positive_version" CHECK (version >= 1), ADD CONSTRAINT "submission_request_hash" CHECK ((octet_length(request_hash) = 32) AND (request_hash <> decode(repeat('00'::text, 32), 'hex'::text))), DROP COLUMN "tenant_id", DROP COLUMN "submitted_at", DROP COLUMN "source_sha256", DROP COLUMN "latest_generation", DROP COLUMN "latest_generation_phase", DROP COLUMN "latest_generation_outcome", DROP COLUMN "active_judgement_id", DROP COLUMN "active_judgement_generation", DROP COLUMN "active_verdict", DROP COLUMN "latest_generation_queued_at", DROP COLUMN "latest_generation_started_at", DROP COLUMN "latest_generation_completed_at", DROP COLUMN "status", DROP COLUMN "judged_at", DROP COLUMN "verdict_version", DROP COLUMN "passed_count", DROP COLUMN "total_count", DROP COLUMN "time_ms", DROP COLUMN "memory_kb", DROP COLUMN "error_message";
-- Create "submission_runs" table
CREATE TABLE "submission_runs" (
  "id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "run_number" bigint NOT NULL,
  "execution_checksum" bytea NOT NULL,
  "lane" character varying NOT NULL DEFAULT 'regular',
  "base_priority" bigint NOT NULL DEFAULT 0,
  "max_attempts" bigint NOT NULL DEFAULT 5,
  "origin_cid" character varying NOT NULL,
  "origin_traceparent" character varying NULL,
  "attempt_count" bigint NOT NULL DEFAULT 0,
  "lease_epoch" bigint NOT NULL DEFAULT 0,
  "lease_until" timestamptz NULL,
  "retry_at" timestamptz NULL,
  "lease_owner" character varying NULL,
  "lease_token_hash" bytea NULL,
  "worker_id" uuid NULL,
  "worker_boot_id" uuid NULL,
  "heartbeat_at" timestamptz NULL,
  "started_at" timestamptz NULL,
  "completed_at" timestamptz NULL,
  "passed_count" bigint NOT NULL DEFAULT 0,
  "compile_diagnostic_summary" character varying NULL,
  "activated_capability_id" uuid NOT NULL,
  "problem_version_id" uuid NOT NULL,
  "runtime_profile_id" uuid NOT NULL,
  "status_id" bigint NOT NULL,
  "submission_id" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "submission_runs_activated_judge_capabilities_submission_runs" FOREIGN KEY ("activated_capability_id") REFERENCES "activated_judge_capabilities" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "submission_runs_problem_versions_submission_runs" FOREIGN KEY ("problem_version_id") REFERENCES "problem_versions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "submission_runs_runtime_profiles_submission_runs" FOREIGN KEY ("runtime_profile_id") REFERENCES "runtime_profiles" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "submission_runs_status_submission_runs" FOREIGN KEY ("status_id") REFERENCES "status" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "submission_runs_submissions_runs" FOREIGN KEY ("submission_id") REFERENCES "submissions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "submission_run_diagnostic_bound" CHECK ((compile_diagnostic_summary IS NULL) OR ((octet_length((compile_diagnostic_summary)::text) >= 1) AND (octet_length((compile_diagnostic_summary)::text) <= 16384))),
  CONSTRAINT "submission_run_execution_bounds" CHECK ((run_number >= 1) AND ((attempt_count >= 0) AND (attempt_count <= 100)) AND (lease_epoch >= 0) AND (passed_count >= 0) AND ((max_attempts >= 1) AND (max_attempts <= 100))),
  CONSTRAINT "submission_run_execution_checksum" CHECK ((octet_length(execution_checksum) = 32) AND (execution_checksum <> decode(repeat('00'::text, 32), 'hex'::text))),
  CONSTRAINT "submission_run_lease_identity" CHECK (((lease_token_hash IS NULL) AND (lease_owner IS NULL) AND (worker_id IS NULL) AND (worker_boot_id IS NULL) AND (heartbeat_at IS NULL)) OR ((lease_token_hash IS NOT NULL) AND (octet_length(lease_token_hash) = 32) AND (lease_owner IS NOT NULL) AND (worker_id IS NOT NULL) AND (worker_boot_id IS NOT NULL) AND (heartbeat_at IS NOT NULL))),
  CONSTRAINT "submission_run_lifecycle" CHECK (((status_id = 10) AND (completed_at IS NULL) AND (lease_until IS NULL) AND (lease_owner IS NULL) AND (lease_token_hash IS NULL) AND (worker_id IS NULL) AND (worker_boot_id IS NULL) AND (passed_count = 0)) OR ((status_id = 11) AND (started_at IS NOT NULL) AND (completed_at IS NULL) AND (lease_until IS NOT NULL) AND (lease_owner IS NOT NULL) AND (lease_token_hash IS NOT NULL) AND (worker_id IS NOT NULL) AND (worker_boot_id IS NOT NULL)) OR (((status_id >= 12) AND (status_id <= 20)) AND (completed_at IS NOT NULL) AND (lease_until IS NULL) AND (lease_owner IS NULL) AND (lease_token_hash IS NULL) AND (worker_id IS NULL) AND (worker_boot_id IS NULL) AND ((status_id = 21) OR (started_at IS NOT NULL))) OR ((status_id = 21) AND (completed_at IS NOT NULL) AND (((lease_until IS NULL) AND (lease_owner IS NULL) AND (lease_token_hash IS NULL) AND (worker_id IS NULL) AND (worker_boot_id IS NULL)) OR ((lease_until IS NOT NULL) AND (lease_owner IS NOT NULL) AND (lease_token_hash IS NOT NULL) AND (worker_id IS NOT NULL) AND (worker_boot_id IS NOT NULL))))),
  CONSTRAINT "submission_run_origin_cid" CHECK ((octet_length((origin_cid)::text) >= 1) AND (octet_length((origin_cid)::text) <= 128)),
  CONSTRAINT "submission_run_origin_traceparent" CHECK ((origin_traceparent IS NULL) OR ((octet_length((origin_traceparent)::text) = 55) AND ((origin_traceparent)::text ~ '^[0-9a-f]{2}-[0-9a-f]{32}-[0-9a-f]{16}-[0-9a-f]{2}$'::text))),
  CONSTRAINT "submission_run_positive_identity" CHECK ((submission_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (problem_version_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (runtime_profile_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (activated_capability_id <> '00000000-0000-0000-0000-000000000000'::uuid)),
  CONSTRAINT "submission_run_retry_schedule" CHECK ((retry_at IS NULL) OR ((status_id = 10) AND (lease_until IS NULL)))
);
-- Create index "submission_runs_active_identity" to table: "submission_runs"
CREATE UNIQUE INDEX "submission_runs_active_identity" ON "submission_runs" ("id", "submission_id", "run_number");
-- Create index "submission_runs_id_submission_identity" to table: "submission_runs"
CREATE UNIQUE INDEX "submission_runs_id_submission_identity" ON "submission_runs" ("id", "submission_id");
-- Create index "submissionrun_status_id_created_at_id" to table: "submission_runs"
CREATE INDEX "submissionrun_status_id_created_at_id" ON "submission_runs" ("status_id", "created_at", "id");
-- Create index "submissionrun_status_id_lane_retry_at_created_at_id" to table: "submission_runs"
CREATE INDEX "submissionrun_status_id_lane_retry_at_created_at_id" ON "submission_runs" ("status_id", "lane", "retry_at", "created_at", "id");
-- Create index "submissionrun_status_id_lease_until" to table: "submission_runs"
CREATE INDEX "submissionrun_status_id_lease_until" ON "submission_runs" ("status_id", "lease_until");
-- Create index "submissionrun_submission_id_created_at_id" to table: "submission_runs"
CREATE INDEX "submissionrun_submission_id_created_at_id" ON "submission_runs" ("submission_id", "created_at", "id");
-- Create index "submissionrun_submission_id_run_number" to table: "submission_runs"
CREATE UNIQUE INDEX "submissionrun_submission_id_run_number" ON "submission_runs" ("submission_id", "run_number");
-- Create index "submissionrun_worker_id_worker_boot_id_status_id" to table: "submission_runs"
CREATE INDEX "submissionrun_worker_id_worker_boot_id_status_id" ON "submission_runs" ("worker_id", "worker_boot_id", "status_id");
-- Modify "user_problem_solves" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "user_problem_solves" DROP CONSTRAINT "user_problem_solve_reward_checksum", DROP CONSTRAINT "user_problem_solve_reward_facts_bound", DROP CONSTRAINT "user_problem_solve_pointer_invariant", ADD CONSTRAINT "user_problem_solve_pointer_invariant" CHECK ((((status)::text = 'unsolved'::text) AND (active_submission_id IS NULL) AND (active_run_id IS NULL) AND (reward_grant_source_id IS NULL) AND (reward_provenance IS NULL) AND (solved_at IS NULL)) OR (((status)::text = 'solved'::text) AND (active_submission_id IS NOT NULL) AND (active_run_id IS NOT NULL) AND (reward_grant_source_id IS NOT NULL) AND (reward_provenance IS NOT NULL) AND (solved_at IS NOT NULL))), DROP COLUMN "tenant_id", DROP COLUMN "active_judgement_id", DROP COLUMN "active_generation", DROP COLUMN "active_problem_revision_id", DROP COLUMN "reward_facts", DROP COLUMN "reward_facts_checksum", DROP COLUMN "active_reward_transition_id", ADD COLUMN "active_run_id" uuid NULL, ADD COLUMN "reward_grant_source_id" uuid NULL, ADD CONSTRAINT "user_problem_solves_active_run_fkey" FOREIGN KEY ("active_run_id", "active_submission_id") REFERENCES "submission_runs" ("id", "submission_id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create index "user_problem_solves_active_run_id_key" to table: "user_problem_solves"
CREATE UNIQUE INDEX "user_problem_solves_active_run_id_key" ON "user_problem_solves" ("active_run_id");
-- Create index "userproblemsolve_active_submission_id" to table: "user_problem_solves"
CREATE INDEX "userproblemsolve_active_submission_id" ON "user_problem_solves" ("active_submission_id");
-- Create index "userproblemsolve_reward_grant_source_id" to table: "user_problem_solves"
CREATE UNIQUE INDEX "userproblemsolve_reward_grant_source_id" ON "user_problem_solves" ("reward_grant_source_id");
-- Modify "materials" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "materials" DROP CONSTRAINT "material_lifecycle_shape", DROP CONSTRAINT "material_publication_pointer_shape", DROP CONSTRAINT "materials_difficulties_materials", DROP CONSTRAINT "material_nonzero_identity", ADD CONSTRAINT "material_nonzero_identity" CHECK ((id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (author_id <> '00000000-0000-0000-0000-000000000000'::uuid)), DROP CONSTRAINT "material_positive_version", ADD CONSTRAINT "material_positive_version" CHECK (version >= 1), ADD CONSTRAINT "material_content_complete" CHECK ((octet_length((title)::text) > 0) AND (octet_length((description)::text) > 0) AND (octet_length((content)::text) > 0) AND (estimated_read_minutes > 0)), ADD CONSTRAINT "material_source_checksum_shape" CHECK (octet_length(source_checksum) = 32), ADD CONSTRAINT "material_status_closed" CHECK (status_id = ANY (ARRAY[(1)::bigint, (2)::bigint])), DROP COLUMN "deleted_at", DROP COLUMN "deleted_by", ALTER COLUMN "title" SET NOT NULL, ALTER COLUMN "description" SET NOT NULL, ALTER COLUMN "content" TYPE character varying, ALTER COLUMN "content" SET NOT NULL, DROP COLUMN "group_id", DROP COLUMN "estimated_read_time", DROP COLUMN "current_slug_id", DROP COLUMN "current_slug_state", DROP COLUMN "status", DROP COLUMN "current_draft_revision_id", DROP COLUMN "published_revision_id", DROP COLUMN "published_render_source_id", DROP COLUMN "published_render_artifact_id", DROP COLUMN "published_render_source_kind", DROP COLUMN "published_source_checksum", DROP COLUMN "published_at", DROP COLUMN "archived_at", DROP COLUMN "view_count", ALTER COLUMN "difficulty_id" SET NOT NULL, DROP COLUMN "category_id", ADD COLUMN "estimated_read_minutes" bigint NOT NULL, ADD COLUMN "render_source_id" uuid NOT NULL, ADD COLUMN "render_source_kind" character varying NOT NULL, ADD COLUMN "source_checksum" bytea NOT NULL, ADD COLUMN "render_artifact_id" uuid NOT NULL, ADD COLUMN "status_id" bigint NOT NULL DEFAULT 1, ADD CONSTRAINT "materials_difficulties_materials" FOREIGN KEY ("difficulty_id") REFERENCES "difficulties" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "materials_render_artifact_identity_fkey" FOREIGN KEY ("render_artifact_id", "render_source_id", "render_source_kind", "source_checksum") REFERENCES "content_render_artifacts" ("id", "render_source_id", "render_source_kind", "source_checksum") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "materials_status_materials" FOREIGN KEY ("status_id") REFERENCES "status" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create index "material_author_id_status_id_created_at_id" to table: "materials"
CREATE INDEX "material_author_id_status_id_created_at_id" ON "materials" ("author_id", "status_id", "created_at", "id");
-- Create index "material_status_id_created_at_id" to table: "materials"
CREATE INDEX "material_status_id_created_at_id" ON "materials" ("status_id", "created_at", "id");
-- Create "material_stats" table
CREATE TABLE "material_stats" (
  "id" uuid NOT NULL,
  "view_count" bigint NOT NULL DEFAULT 0,
  "material_id" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "material_stats_materials_stats" FOREIGN KEY ("material_id") REFERENCES "materials" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "material_stats_identity" CHECK ((id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (material_id <> '00000000-0000-0000-0000-000000000000'::uuid)),
  CONSTRAINT "material_stats_view_count" CHECK (view_count >= 0)
);
-- Create index "material_stats_material_id_key" to table: "material_stats"
CREATE UNIQUE INDEX "material_stats_material_id_key" ON "material_stats" ("material_id");
-- Create index "materialstats_material_id" to table: "material_stats"
CREATE UNIQUE INDEX "materialstats_material_id" ON "material_stats" ("material_id");
-- Create "material_versions" table
CREATE TABLE "material_versions" (
  "id" uuid NOT NULL,
  "version" bigint NOT NULL,
  "snapshot" jsonb NOT NULL,
  "snapshot_checksum" bytea NOT NULL,
  "render_source_id" uuid NOT NULL,
  "render_source_kind" character varying NOT NULL,
  "source_checksum" bytea NOT NULL,
  "render_artifact_id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "material_id" uuid NOT NULL,
  "created_by" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "material_versions_materials_versions" FOREIGN KEY ("material_id") REFERENCES "materials" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "material_versions_render_artifact_identity_fkey" FOREIGN KEY ("render_artifact_id", "render_source_id", "render_source_kind", "source_checksum") REFERENCES "content_render_artifacts" ("id", "render_source_id", "render_source_kind", "source_checksum") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "material_versions_render_source_identity_fkey" FOREIGN KEY ("render_source_id", "id", "render_source_kind", "source_checksum") REFERENCES "content_render_sources" ("id", "owner_content_id", "source_kind", "source_checksum") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "material_versions_users_created_material_versions" FOREIGN KEY ("created_by") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "material_version_checksum_shape" CHECK ((octet_length(snapshot_checksum) = 32) AND (octet_length(source_checksum) = 32)),
  CONSTRAINT "material_version_identity" CHECK ((id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (material_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (created_by <> '00000000-0000-0000-0000-000000000000'::uuid) AND (render_source_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (render_artifact_id <> '00000000-0000-0000-0000-000000000000'::uuid)),
  CONSTRAINT "material_version_positive" CHECK (version >= 1)
);
-- Create index "materialversion_material_id_version" to table: "material_versions"
CREATE UNIQUE INDEX "materialversion_material_id_version" ON "material_versions" ("material_id", "version");
-- Modify "oauth_flows" table
ALTER TABLE "oauth_flows" ADD CONSTRAINT "oauth_flow_completion_shape" CHECK (((completion_ticket_id IS NULL) AND (ticket_hash IS NULL) AND (provider_subject IS NULL) AND (provider_profile_ciphertext IS NULL) AND (bound_user_id IS NULL) AND (completion_expires_at IS NULL) AND (completion_consumed_at IS NULL)) OR ((completion_ticket_id IS NOT NULL) AND (ticket_hash IS NOT NULL) AND (octet_length(ticket_hash) = 32) AND (provider_subject IS NOT NULL) AND (length((provider_subject)::text) > 0) AND (provider_profile_ciphertext IS NOT NULL) AND (octet_length(provider_profile_ciphertext) > 1) AND (completion_expires_at IS NOT NULL) AND (consumed_at IS NOT NULL) AND ((status)::text = 'consumed'::text) AND (completion_expires_at > consumed_at) AND ((((purpose)::text = 'login'::text) AND (bound_user_id IS NULL)) OR (((purpose)::text = 'link'::text) AND (bound_user_id IS NOT NULL))) AND ((completion_consumed_at IS NULL) OR ((completion_consumed_at >= consumed_at) AND (completion_expires_at > completion_consumed_at))))), ADD COLUMN "completion_ticket_id" uuid NULL, ADD COLUMN "ticket_hash" bytea NULL, ADD COLUMN "provider_subject" character varying NULL, ADD COLUMN "provider_profile_ciphertext" bytea NULL, ADD COLUMN "completion_expires_at" timestamptz NULL, ADD COLUMN "completion_consumed_at" timestamptz NULL, ADD COLUMN "bound_user_id" uuid NULL, ADD CONSTRAINT "oauth_flows_users_oauth_flows" FOREIGN KEY ("bound_user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE SET NULL;
-- Create index "oauthflow_completion_ticket_id" to table: "oauth_flows"
CREATE UNIQUE INDEX "oauthflow_completion_ticket_id" ON "oauth_flows" ("completion_ticket_id") WHERE (completion_ticket_id IS NOT NULL);
-- Create index "oauthflow_status_completion_expires_at" to table: "oauth_flows"
CREATE INDEX "oauthflow_status_completion_expires_at" ON "oauth_flows" ("status", "completion_expires_at") WHERE (completion_ticket_id IS NOT NULL);
-- Create index "oauthflow_ticket_hash" to table: "oauth_flows"
CREATE UNIQUE INDEX "oauthflow_ticket_hash" ON "oauth_flows" ("ticket_hash") WHERE (ticket_hash IS NOT NULL);
-- Modify "onboarding_trait_offers" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "onboarding_trait_offers" DROP CONSTRAINT "onboarding_trait_offer_consumption_shape", ADD CONSTRAINT "onboarding_trait_offer_consumption_shape" CHECK ((((status)::text = 'consumed'::text) AND (consumed_at IS NOT NULL)) OR (((status)::text <> 'consumed'::text) AND (consumed_at IS NULL))), DROP CONSTRAINT "onboarding_trait_offer_nonzero_identity", ADD CONSTRAINT "onboarding_trait_offer_nonzero_identity" CHECK ((id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (user_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (idempotency_key <> '00000000-0000-0000-0000-000000000000'::uuid) AND (root_bone_trait_id <> '00000000-0000-0000-0000-000000000000'::uuid)), ADD CONSTRAINT "onboarding_trait_offer_talent_snapshot_shape" CHECK ((jsonb_typeof(talent_snapshot) = 'array'::text) AND (jsonb_array_length(talent_snapshot) = 6)), DROP COLUMN "tenant_id", DROP COLUMN "pre_session_id", DROP COLUMN "consumed_by_user_id", ADD COLUMN "talent_snapshot" jsonb NOT NULL, ADD COLUMN "user_id" uuid NOT NULL, ADD CONSTRAINT "onboarding_trait_offers_users_trait_offers" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create index "onboardingtraitoffer_user_id" to table: "onboarding_trait_offers"
CREATE UNIQUE INDEX "onboardingtraitoffer_user_id" ON "onboarding_trait_offers" ("user_id") WHERE ((status)::text = 'issued'::text);
-- Create index "onboardingtraitoffer_user_id_idempotency_key" to table: "onboarding_trait_offers"
CREATE UNIQUE INDEX "onboardingtraitoffer_user_id_idempotency_key" ON "onboarding_trait_offers" ("user_id", "idempotency_key");
-- Create index "onboardingtraitoffer_user_id_offer_sequence" to table: "onboarding_trait_offers"
CREATE UNIQUE INDEX "onboardingtraitoffer_user_id_offer_sequence" ON "onboarding_trait_offers" ("user_id", "offer_sequence");
-- Create index "onboardingtraitoffer_user_id_status_offer_sequence" to table: "onboarding_trait_offers"
CREATE INDEX "onboardingtraitoffer_user_id_status_offer_sequence" ON "onboarding_trait_offers" ("user_id", "status", "offer_sequence");
-- Create "organization_invitations" table
CREATE TABLE "organization_invitations" (
  "id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "status" character varying NOT NULL DEFAULT 'pending',
  "expires_at" timestamptz NOT NULL,
  "responded_at" timestamptz NULL,
  "organization_id" uuid NOT NULL,
  "invited_user_id" uuid NOT NULL,
  "invited_by" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "organization_invitations_organizations_invitations" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "organization_invitations_users_organization_invitations" FOREIGN KEY ("invited_user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "organization_invitations_users_sent_organization_invitations" FOREIGN KEY ("invited_by") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "organization_invitations_status_check" CHECK ((status)::text = ANY ((ARRAY['pending'::character varying, 'accepted'::character varying, 'declined'::character varying, 'revoked'::character varying, 'expired'::character varying])::text[]))
);
-- Create index "organizationinvitation_invited_user_id_status" to table: "organization_invitations"
CREATE INDEX "organizationinvitation_invited_user_id_status" ON "organization_invitations" ("invited_user_id", "status");
-- Create index "organizationinvitation_organization_id_invited_user_id_status" to table: "organization_invitations"
CREATE INDEX "organizationinvitation_organization_id_invited_user_id_status" ON "organization_invitations" ("organization_id", "invited_user_id", "status");
-- Create index "organizationinvitation_pending_invitee" to table: "organization_invitations"
CREATE UNIQUE INDEX "organizationinvitation_pending_invitee" ON "organization_invitations" ("organization_id", "invited_user_id") WHERE ((status)::text = 'pending'::text);
-- Create "organization_memberships" table
CREATE TABLE "organization_memberships" (
  "id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "status" character varying NOT NULL DEFAULT 'active',
  "joined_at" timestamptz NOT NULL,
  "left_at" timestamptz NULL,
  "organization_id" uuid NOT NULL,
  "user_id" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "organization_memberships_organizations_memberships" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "organization_memberships_users_organization_memberships" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "organization_membership_lifecycle" CHECK ((((status)::text = 'left'::text) AND (left_at IS NOT NULL)) OR (((status)::text <> 'left'::text) AND (left_at IS NULL))),
  CONSTRAINT "organization_membership_status_closed" CHECK ((status)::text = ANY ((ARRAY['active'::character varying, 'suspended'::character varying, 'left'::character varying])::text[]))
);
-- Create index "organizationmembership_organization_id_status" to table: "organization_memberships"
CREATE INDEX "organizationmembership_organization_id_status" ON "organization_memberships" ("organization_id", "status");
-- Create index "organizationmembership_organization_id_user_id" to table: "organization_memberships"
CREATE UNIQUE INDEX "organizationmembership_organization_id_user_id" ON "organization_memberships" ("organization_id", "user_id");
-- Create index "organizationmembership_user_id_status" to table: "organization_memberships"
CREATE INDEX "organizationmembership_user_id_status" ON "organization_memberships" ("user_id", "status");
-- Modify "outbox_events" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "outbox_events" DROP CONSTRAINT "outbox_events_tenants_outbox_events", DROP CONSTRAINT "outbox_state_timestamps", ADD CONSTRAINT "outbox_state_timestamps" CHECK ((((state)::text = 'pending'::text) AND (lease_owner IS NULL) AND (published_at IS NULL) AND (dead_at IS NULL) AND (cancelled_at IS NULL)) OR (((state)::text = 'leased'::text) AND (lease_owner IS NOT NULL) AND (published_at IS NULL) AND (dead_at IS NULL) AND (cancelled_at IS NULL)) OR (((state)::text = 'published'::text) AND (lease_owner IS NULL) AND (published_at IS NOT NULL) AND (dead_at IS NULL) AND (cancelled_at IS NULL)) OR (((state)::text = 'dead'::text) AND (lease_owner IS NULL) AND (published_at IS NULL) AND (dead_at IS NOT NULL) AND (cancelled_at IS NULL)) OR (((state)::text = 'cancelled'::text) AND (lease_owner IS NULL) AND (published_at IS NULL) AND (dead_at IS NULL) AND (cancelled_at IS NOT NULL))), ADD CONSTRAINT "outbox_payload_retention_shape" CHECK ((((event_type)::text = ANY ((ARRAY['identity.security_email.password_reset.v1'::character varying, 'identity.security_email.recovery_contact_verification.v1'::character varying])::text[])) AND (payload_expires_at IS NOT NULL) AND (((payload IS NOT NULL) AND (payload_erased_at IS NULL) AND ((state)::text = ANY ((ARRAY['pending'::character varying, 'leased'::character varying])::text[]))) OR ((payload IS NULL) AND (payload_erased_at IS NOT NULL) AND ((state)::text = ANY ((ARRAY['published'::character varying, 'dead'::character varying, 'cancelled'::character varying])::text[]))))) OR (((event_type)::text <> ALL ((ARRAY['identity.security_email.password_reset.v1'::character varying, 'identity.security_email.recovery_contact_verification.v1'::character varying])::text[])) AND (payload IS NOT NULL) AND (payload_expires_at IS NULL) AND (payload_erased_at IS NULL) AND (cancelled_at IS NULL))), ALTER COLUMN "payload" DROP NOT NULL, ADD COLUMN "payload_expires_at" timestamptz NULL, ADD COLUMN "payload_erased_at" timestamptz NULL, ADD COLUMN "cancelled_at" timestamptz NULL, ADD CONSTRAINT "outbox_events_organizations_outbox_events" FOREIGN KEY ("tenant_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE RESTRICT;
-- Create index "outboxevent_payload_expires_at" to table: "outbox_events"
CREATE INDEX "outboxevent_payload_expires_at" ON "outbox_events" ("payload_expires_at") WHERE (payload_expires_at IS NOT NULL);
-- Create index "outboxevent_state_cancelled_at" to table: "outbox_events"
CREATE INDEX "outboxevent_state_cancelled_at" ON "outbox_events" ("state", "cancelled_at");
-- Create "problem_stats" table
CREATE TABLE "problem_stats" (
  "id" uuid NOT NULL,
  "submission_count" bigint NOT NULL DEFAULT 0,
  "accepted_count" bigint NOT NULL DEFAULT 0,
  "problem_id" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "problem_stats_problems_stats" FOREIGN KEY ("problem_id") REFERENCES "problems" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "problem_stats_nonnegative_counts" CHECK ((submission_count >= 0) AND (accepted_count >= 0) AND (accepted_count <= submission_count))
);
-- Create index "problem_stats_problem_id_key" to table: "problem_stats"
CREATE UNIQUE INDEX "problem_stats_problem_id_key" ON "problem_stats" ("problem_id");
-- Create "ranking_entries" table
CREATE TABLE "ranking_entries" (
  "id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "board" smallint NOT NULL,
  "position" smallint NOT NULL,
  "score" bigint NOT NULL,
  "user_id" uuid NOT NULL,
  PRIMARY KEY ("board", "position"),
  CONSTRAINT "ranking_entries_board_user_key" UNIQUE ("board", "user_id") DEFERRABLE INITIALLY DEFERRED,
  CONSTRAINT "ranking_entries_users_daily_rankings" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "ranking_entry_board_range" CHECK ((board >= 1) AND (board <= 7)),
  CONSTRAINT "ranking_entry_position_range" CHECK (("position" >= 1) AND ("position" <= 10)),
  CONSTRAINT "ranking_entry_score_nonnegative" CHECK (score >= 0)
);
-- Create index "ranking_entries_id_key" to table: "ranking_entries"
CREATE UNIQUE INDEX "ranking_entries_id_key" ON "ranking_entries" ("id");
-- Modify "rating_sequence_slots" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "rating_sequence_slots" DROP COLUMN "tenant_id", ADD COLUMN "organization_rating_sequence_slots" uuid NULL, ADD CONSTRAINT "rating_sequence_slots_organizations_rating_sequence_slots" FOREIGN KEY ("organization_rating_sequence_slots") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE SET NULL;
-- Create index "ratingsequenceslot_contest_id" to table: "rating_sequence_slots"
CREATE UNIQUE INDEX "ratingsequenceslot_contest_id" ON "rating_sequence_slots" ("contest_id");
-- Create index "ratingsequenceslot_effective_end_at_contest_id" to table: "rating_sequence_slots"
CREATE UNIQUE INDEX "ratingsequenceslot_effective_end_at_contest_id" ON "rating_sequence_slots" ("effective_end_at", "contest_id");
-- Create index "ratingsequenceslot_rating_sequence" to table: "rating_sequence_slots"
CREATE UNIQUE INDEX "ratingsequenceslot_rating_sequence" ON "rating_sequence_slots" ("rating_sequence");
-- Create "submission_test_results" table
CREATE TABLE "submission_test_results" (
  "id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "test_number" bigint NOT NULL,
  "time_ms" bigint NOT NULL,
  "memory_kb" bigint NOT NULL,
  "status_id" bigint NOT NULL,
  "run_id" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "submission_test_results_status_submission_test_results" FOREIGN KEY ("status_id") REFERENCES "status" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "submission_test_results_submission_runs_test_results" FOREIGN KEY ("run_id") REFERENCES "submission_runs" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "submission_test_result_measurements" CHECK ((test_number >= 1) AND (time_ms >= 0) AND (memory_kb >= 0) AND ((status_id >= 12) AND (status_id <= 19))),
  CONSTRAINT "submission_test_result_nonzero_run" CHECK (run_id <> '00000000-0000-0000-0000-000000000000'::uuid)
);
-- Create index "submissiontestresult_run_id_test_number" to table: "submission_test_results"
CREATE UNIQUE INDEX "submissiontestresult_run_id_test_number" ON "submission_test_results" ("run_id", "test_number");
-- Create index "submissiontestresult_status_id_created_at_id" to table: "submission_test_results"
CREATE INDEX "submissiontestresult_status_id_created_at_id" ON "submission_test_results" ("status_id", "created_at", "id");
-- Modify "progression_ledger_entries" table
-- inventory:allow-destructive Fresh-schema closeout replaces obsolete columns and constraints.
ALTER TABLE "progression_ledger_entries" DROP CONSTRAINT "progression_ledger_nonzero_identity", ADD CONSTRAINT "progression_ledger_nonzero_identity" CHECK ((id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (user_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (source_aggregate_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (source_event_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND ((reversed_entry_id IS NULL) OR ((reversed_entry_id <> '00000000-0000-0000-0000-000000000000'::uuid) AND (reversed_entry_id <> id)))), DROP CONSTRAINT "progression_ledger_rule_shape", ADD CONSTRAINT "progression_ledger_rule_shape" CHECK ((((kind)::text = ANY ((ARRAY['grant'::character varying, 'reversal'::character varying])::text[])) AND (reward_rule_revision_id IS NOT NULL)) OR (((kind)::text <> ALL ((ARRAY['grant'::character varying, 'reversal'::character varying])::text[])) AND (reward_rule_revision_id IS NULL))), DROP COLUMN "tenant_id", DROP COLUMN "source_transition_id", DROP COLUMN "reward_profile_revision_id";
-- Create index "progressionledgerentry_id_source_event_id_source_aggregate_id_u" to table: "progression_ledger_entries"
CREATE UNIQUE INDEX "progressionledgerentry_id_source_event_id_source_aggregate_id_u" ON "progression_ledger_entries" ("id", "source_event_id", "source_aggregate_id", "user_id", "source_aggregate_version", "kind");
-- Create index "progressionledgerentry_user_id_progression_version" to table: "progression_ledger_entries"
CREATE UNIQUE INDEX "progressionledgerentry_user_id_progression_version" ON "progression_ledger_entries" ("user_id", "progression_version");
-- Drop "auth_refresh_receipts" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "auth_refresh_receipts";
-- Drop "auth_session_command_receipts" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "auth_session_command_receipts";
-- Drop "auth_session_issuance_receipts" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "auth_session_issuance_receipts";
-- Drop "contest_draft_problems" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "contest_draft_problems";
-- Drop "contest_registration_transitions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "contest_registration_transitions";
-- Drop "contest_scoring_attempts" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "contest_scoring_attempts";
-- Drop "contest_transitions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "contest_transitions";
-- Drop "cultivation_ranking_privacy_changes" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "cultivation_ranking_privacy_changes";
-- Drop "cultivation_ranking_projections" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "cultivation_ranking_projections";
-- Drop "cultivation_ranking_states" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "cultivation_ranking_states";
-- Drop "oauth_completion_tickets" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "oauth_completion_tickets";
-- Drop "onboarding_trait_offer_talents" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "onboarding_trait_offer_talents";
-- Drop "operation_control_receipts" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "operation_control_receipts";
-- Drop "profile_schema_states" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "profile_schema_states";
-- Drop "recovery_contact_command_receipts" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "recovery_contact_command_receipts";
-- Drop "solve_reward_processed_transitions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "solve_reward_processed_transitions";
-- Drop "user_solved_problems" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "user_solved_problems";
-- Drop "attribute_definition_revisions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "attribute_definition_revisions";
-- Drop "judge_test_results" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "judge_test_results";
-- Drop "user_problem_solve_transitions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "user_problem_solve_transitions";
-- Drop "submission_judgements" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "submission_judgements";
-- Drop "judge_attempts" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "judge_attempts";
-- Drop "judge_jobs" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "judge_jobs";
-- Drop "judge_specs" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "judge_specs";
-- Drop "problem_revisions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "problem_revisions";
-- Drop "difficulty_revisions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "difficulty_revisions";
-- Drop "tag_revision_elements" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "tag_revision_elements";
-- Drop "element_revisions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "element_revisions";
-- Drop "material_revision_tags" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "material_revision_tags";
-- Drop "material_revisions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "material_revisions";
-- Drop "material_categories" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "material_categories";
-- Drop "material_slugs" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "material_slugs";
-- Drop "security_email_deliveries" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "security_email_deliveries";
-- Drop "password_reset_tokens" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "password_reset_tokens";
-- Drop "recovery_contact_verification_tokens" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "recovery_contact_verification_tokens";
-- Drop "tag_revisions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "tag_revisions";
-- Drop "tenant_invitations" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "tenant_invitations";
-- Drop "tenant_memberships" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "tenant_memberships";
-- Drop "tenant_roles" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "tenant_roles";
-- Drop "tenants" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "tenants";
-- Drop "testcase_revisions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "testcase_revisions";
-- Drop "test_assets" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "test_assets";
-- Drop "test_cases" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "test_cases";
-- Drop "testcase_groups" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "testcase_groups";
-- Drop "testset_revisions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "testset_revisions";
-- Drop "user_reward_profile_traits" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "user_reward_profile_traits";
-- Drop "user_reward_profile_revisions" table
-- inventory:allow-destructive Fresh-schema closeout removes superseded persistence objects.
DROP TABLE "user_reward_profile_revisions";

WITH seed (
  id, name_key, description_key,
  en_name, en_description, vi_name, vi_description
) AS (
  VALUES
    (1, 'status.content.published.name', 'status.content.published.description', 'Published', 'Available to readers.', 'Đã xuất bản', 'Đang hiển thị cho người dùng.'),
    (2, 'status.content.archived.name', 'status.content.archived.description', 'Archived', 'Hidden from normal browsing.', 'Đã lưu trữ', 'Đã ẩn khỏi danh sách thông thường.'),
    (10, 'status.submission.queued.name', 'status.submission.queued.description', 'Queued', 'Waiting for a judge worker.', 'Đang chờ', 'Đang chờ worker chấm bài.'),
    (11, 'status.submission.judging.name', 'status.submission.judging.description', 'Judging', 'A judge worker is evaluating the submission.', 'Đang chấm', 'Worker đang chấm bài nộp.'),
    (12, 'status.submission.accepted.name', 'status.submission.accepted.description', 'Accepted', 'All tests passed.', 'Chấp nhận', 'Tất cả bộ kiểm thử đều đạt.'),
    (13, 'status.submission.wrong_answer.name', 'status.submission.wrong_answer.description', 'Wrong answer', 'At least one answer did not match.', 'Sai đáp án', 'Có ít nhất một kết quả không khớp.'),
    (14, 'status.submission.compile_error.name', 'status.submission.compile_error.description', 'Compile error', 'The submitted source did not compile.', 'Lỗi biên dịch', 'Mã nguồn không biên dịch được.'),
    (15, 'status.submission.runtime_error.name', 'status.submission.runtime_error.description', 'Runtime error', 'The program failed while running.', 'Lỗi chạy', 'Chương trình gặp lỗi khi chạy.'),
    (16, 'status.submission.time_limit_exceeded.name', 'status.submission.time_limit_exceeded.description', 'Time limit exceeded', 'The program exceeded its time limit.', 'Quá thời gian', 'Chương trình vượt quá giới hạn thời gian.'),
    (17, 'status.submission.memory_limit_exceeded.name', 'status.submission.memory_limit_exceeded.description', 'Memory limit exceeded', 'The program exceeded its memory limit.', 'Quá bộ nhớ', 'Chương trình vượt quá giới hạn bộ nhớ.'),
    (18, 'status.submission.process_limit_exceeded.name', 'status.submission.process_limit_exceeded.description', 'Process limit exceeded', 'The program exceeded its process limit.', 'Quá số tiến trình', 'Chương trình vượt quá giới hạn tiến trình.'),
    (19, 'status.submission.output_limit_exceeded.name', 'status.submission.output_limit_exceeded.description', 'Output limit exceeded', 'The program exceeded its output limit.', 'Quá dung lượng đầu ra', 'Chương trình vượt quá giới hạn đầu ra.'),
    (20, 'status.submission.system_error.name', 'status.submission.system_error.description', 'System error', 'The judge could not complete evaluation.', 'Lỗi hệ thống', 'Hệ thống chấm không thể hoàn tất việc đánh giá.'),
    (21, 'status.submission.cancelled.name', 'status.submission.cancelled.description', 'Cancelled', 'The evaluation was cancelled.', 'Đã hủy', 'Lượt chấm đã bị hủy.')
), status_rows AS (
  INSERT INTO "status" (id, name, description)
  SELECT id, name_key, description_key FROM seed
  RETURNING id
), translations AS (
  SELECT key, locale, value
  FROM seed
  CROSS JOIN LATERAL (VALUES
    ('en', en_name, en_description),
    ('vi', vi_name, vi_description)
  ) AS localized(locale, name_value, description_value)
  CROSS JOIN LATERAL (VALUES
    (name_key, name_value),
    (description_key, description_value)
  ) AS message(key, value)
)
INSERT INTO i18n_translations (domain, key, locale, form, value)
SELECT 'status', key, locale, 'other', value FROM translations;

INSERT INTO "status" (id, name, description) VALUES
  (30, 'status.user.invited.name', 'status.user.invited.description'),
  (31, 'status.user.active.name', 'status.user.active.description'),
  (32, 'status.user.suspended.name', 'status.user.suspended.description'),
  (33, 'status.user.deleted.name', 'status.user.deleted.description');

INSERT INTO i18n_translations (domain, key, locale, form, value) VALUES
  ('status', 'status.user.invited.name', 'en', 'other', 'Invited'),
  ('status', 'status.user.invited.description', 'en', 'other', 'The account is waiting for activation.'),
  ('status', 'status.user.active.name', 'en', 'other', 'Active'),
  ('status', 'status.user.active.description', 'en', 'other', 'The account can sign in.'),
  ('status', 'status.user.suspended.name', 'en', 'other', 'Suspended'),
  ('status', 'status.user.suspended.description', 'en', 'other', 'The account is temporarily blocked.'),
  ('status', 'status.user.deleted.name', 'en', 'other', 'Deleted'),
  ('status', 'status.user.deleted.description', 'en', 'other', 'The account has been deleted.'),
  ('status', 'status.user.invited.name', 'vi', 'other', 'Được mời'),
  ('status', 'status.user.invited.description', 'vi', 'other', 'Tài khoản đang chờ kích hoạt.'),
  ('status', 'status.user.active.name', 'vi', 'other', 'Đang hoạt động'),
  ('status', 'status.user.active.description', 'vi', 'other', 'Tài khoản có thể đăng nhập.'),
  ('status', 'status.user.suspended.name', 'vi', 'other', 'Tạm khóa'),
  ('status', 'status.user.suspended.description', 'vi', 'other', 'Tài khoản đang bị tạm khóa.'),
  ('status', 'status.user.deleted.name', 'vi', 'other', 'Đã xóa'),
  ('status', 'status.user.deleted.description', 'vi', 'other', 'Tài khoản đã bị xóa.')
ON CONFLICT (domain, key, locale, form) DO UPDATE SET value = EXCLUDED.value;

INSERT INTO "status" (id, name, description) VALUES
  (40, 'status.attribute.active.name', 'status.attribute.active.description'),
  (41, 'status.attribute.archived.name', 'status.attribute.archived.description');

INSERT INTO i18n_translations (domain, key, locale, form, value) VALUES
  ('status', 'status.attribute.active.name', 'en', 'other', 'Active'),
  ('status', 'status.attribute.active.description', 'en', 'other', 'Available for profile forms and values.'),
  ('status', 'status.attribute.archived.name', 'en', 'other', 'Archived'),
  ('status', 'status.attribute.archived.description', 'en', 'other', 'Hidden from profile forms and value updates.'),
  ('status', 'status.attribute.active.name', 'vi', 'other', 'Đang hoạt động'),
  ('status', 'status.attribute.active.description', 'vi', 'other', 'Được dùng trong biểu mẫu và giá trị hồ sơ.'),
  ('status', 'status.attribute.archived.name', 'vi', 'other', 'Đã lưu trữ'),
  ('status', 'status.attribute.archived.description', 'vi', 'other', 'Ẩn khỏi biểu mẫu và cập nhật giá trị hồ sơ.')
ON CONFLICT (domain, key, locale, form) DO UPDATE SET value = EXCLUDED.value;

INSERT INTO "status" (id, name, description)
VALUES
  (50, 'status.contest.draft.name', 'status.contest.draft.description'),
  (51, 'status.contest.upcoming.name', 'status.contest.upcoming.description'),
  (52, 'status.contest.running.name', 'status.contest.running.description'),
  (53, 'status.contest.ended.name', 'status.contest.ended.description'),
  (54, 'status.contest.cancelled.name', 'status.contest.cancelled.description'),
  (60, 'status.contest_registration.registered.name', 'status.contest_registration.registered.description'),
  (61, 'status.contest_registration.withdrawn.name', 'status.contest_registration.withdrawn.description'),
  (62, 'status.contest_registration.banned.name', 'status.contest_registration.banned.description')
ON CONFLICT (id) DO UPDATE
SET name = EXCLUDED.name, description = EXCLUDED.description;

WITH translations (key, locale, value) AS (
  VALUES
    ('status.contest.draft.name', 'en', 'Draft'),
    ('status.contest.draft.description', 'en', 'Contest is not published.'),
    ('status.contest.draft.name', 'vi', 'Bản nháp'),
    ('status.contest.draft.description', 'vi', 'Cuộc thi chưa được công bố.'),
    ('status.contest.upcoming.name', 'en', 'Upcoming'),
    ('status.contest.upcoming.description', 'en', 'Contest is published and has not started.'),
    ('status.contest.upcoming.name', 'vi', 'Sắp diễn ra'),
    ('status.contest.upcoming.description', 'vi', 'Cuộc thi đã công bố và chưa bắt đầu.'),
    ('status.contest.running.name', 'en', 'Running'),
    ('status.contest.running.description', 'en', 'Contest is accepting submissions.'),
    ('status.contest.running.name', 'vi', 'Đang diễn ra'),
    ('status.contest.running.description', 'vi', 'Cuộc thi đang nhận bài nộp.'),
    ('status.contest.ended.name', 'en', 'Ended'),
    ('status.contest.ended.description', 'en', 'Contest has ended.'),
    ('status.contest.ended.name', 'vi', 'Đã kết thúc'),
    ('status.contest.ended.description', 'vi', 'Cuộc thi đã kết thúc.'),
    ('status.contest.cancelled.name', 'en', 'Cancelled'),
    ('status.contest.cancelled.description', 'en', 'Contest was cancelled.'),
    ('status.contest.cancelled.name', 'vi', 'Đã hủy'),
    ('status.contest.cancelled.description', 'vi', 'Cuộc thi đã bị hủy.'),
    ('status.contest_registration.registered.name', 'en', 'Registered'),
    ('status.contest_registration.registered.description', 'en', 'User is registered for the contest.'),
    ('status.contest_registration.registered.name', 'vi', 'Đã đăng ký'),
    ('status.contest_registration.registered.description', 'vi', 'Người dùng đã đăng ký cuộc thi.'),
    ('status.contest_registration.withdrawn.name', 'en', 'Withdrawn'),
    ('status.contest_registration.withdrawn.description', 'en', 'User withdrew from the contest.'),
    ('status.contest_registration.withdrawn.name', 'vi', 'Đã rút đăng ký'),
    ('status.contest_registration.withdrawn.description', 'vi', 'Người dùng đã rút đăng ký cuộc thi.'),
    ('status.contest_registration.banned.name', 'en', 'Banned'),
    ('status.contest_registration.banned.description', 'en', 'User is banned from the contest.'),
    ('status.contest_registration.banned.name', 'vi', 'Bị cấm'),
    ('status.contest_registration.banned.description', 'vi', 'Người dùng bị cấm tham gia cuộc thi.')
)
INSERT INTO i18n_translations (domain, key, locale, form, value)
SELECT 'status', key, locale, 'other', value FROM translations
ON CONFLICT (domain, key, locale, form) DO UPDATE SET value = EXCLUDED.value;

INSERT INTO "authorization_resources" ("id", "key", "label", "description", "display_order", "catalog_revision", "active") VALUES
  ('4e42de2e-50b8-5d57-959a-c92785b5593f', 'attribute_definition', 'Profile attributes', 'Manage the schema used by user profile attributes.', 0, 1, true),
  ('84ef3011-2ab7-5461-b65f-e18dee95c92b', 'audit', 'Audit', 'Search immutable administrative and security event records.', 1, 1, true),
  ('d17220b5-404f-573d-9dba-0d5f0621c9f6', 'authorization', 'Authorization', 'Grant roles and manage authorization policies.', 2, 1, true),
  ('496cd7a9-ee2b-56ad-8e45-67cf8744de1d', 'contest', 'Contests', 'Create, schedule, and administer programming contests.', 3, 1, true),
  ('188f3e36-4338-51c2-9f25-b17ed6bcc4ac', 'cultivation_ledger', 'Cultivation ledger', 'Inspect immutable progression history and issue audited compensating entries.', 4, 1, true),
  ('d2cc5cd1-64c2-59f6-8fa5-679cf2b13116', 'cultivation_reward_rule', 'Cultivation reward rules', 'Inspect and publish effective-dated reward formula revisions.', 5, 1, true),
  ('26e3b874-3cac-5e8d-b3f8-c47ad939da01', 'difficulty', 'Difficulties', 'Manage the problem difficulty catalog.', 6, 1, true),
  ('01b3dfb5-d56e-5d5d-8e21-33d452f676f5', 'element', 'Elements', 'Manage cultivation elements and their presentation.', 7, 1, true),
  ('d47596c1-1420-557f-a34a-1345f7c1f5cf', 'i18n', 'Translations', 'Manage Judgify''s localized catalog values.', 8, 1, true),
  ('1efe4f31-1014-5dfc-bcaa-766297e9ce9b', 'judge', 'Judge operations', 'Inspect judge workers, durable queue health, and activated runtime capabilities.', 9, 1, true),
  ('540b6271-a690-507c-9441-39752686b0d8', 'level', 'Levels', 'Manage cultivation progression levels.', 10, 1, true),
  ('c28d12ca-01d4-57ac-be1d-879e9960a134', 'material', 'Materials', 'Manage learning materials and editorial content.', 11, 1, true),
  ('59bd9c3f-4bfe-5246-8ce8-344255d29884', 'notification', 'Notification campaigns', 'Compose, schedule, and inspect accountable notification broadcasts.', 13, 1, true),
  ('6c941a93-d4c7-54e2-a3e8-21308f67aab1', 'observability', 'Observability', 'Inspect process diagnostics and open time-bounded audited debug windows.', 14, 1, true),
  ('56ab15be-1c0b-595b-9cf0-89410eac7c91', 'operation', 'Operations', 'Inspect and control durable administrative operations.', 15, 1, true),
  ('b43d7420-c1d3-51fd-b69b-1534e79f6993', 'problem', 'Problems', 'Create and maintain programming problems.', 16, 1, true),
  ('58921f84-dfdb-5b86-b4df-6d7c2197147d', 'rank', 'Ranks', 'Manage cultivation ranks and progression thresholds.', 17, 1, true),
  ('7cd1dc55-ba6a-56ce-968c-818d79174f18', 'rarity', 'Rarities', 'Manage rarity tiers used by cultivation rewards.', 18, 1, true),
  ('ee114882-86bf-54e0-ab11-4c8185049a84', 'role', 'Roles and permissions', 'Manage roles and their authorization policies.', 19, 1, true),
  ('6d2fb676-b3f4-56d2-a4d3-650831b902fc', 'submission', 'Submissions', 'Monitor submission summaries and separately control access to contestant source and judge diagnostics.', 20, 1, true),
  ('8b73e6d9-47db-5f35-8370-c81ea3081a0b', 'tag', 'Tags', 'Manage problem taxonomy and tags.', 21, 1, true),
  ('6c89794e-39c6-58c1-a9ab-0d32a9111ec2', 'trait', 'Traits', 'Manage cultivation traits and their effects.', 22, 1, true),
  ('e277ccea-9ab5-5e6e-bfa6-90c45ae6e5d2', 'user', 'Users', 'Manage user accounts and role assignments.', 23, 1, true),
  ('bdab8d83-a4f9-5e59-b422-2805884d218d', 'user_trait', 'User trait projection', 'Read the compatibility projection derived from effective-dated reward profiles.', 24, 1, true)
ON CONFLICT ("key") DO NOTHING;

INSERT INTO "authorization_actions" ("id", "resource_id", "key", "label", "description", "display_order", "catalog_revision", "active")
SELECT seeded."id"::uuid, resource."id", seeded."key", seeded."label", seeded."description", seeded."display_order", 1, true
FROM (VALUES
  ('attribute_definition', 'create', '5ff78858-514d-5029-80a2-871793ea671a', 'Create', 'Create new records.', 0),
  ('attribute_definition', 'delete', '2d33c8cd-f111-5601-964e-ce667edfbfba', 'Delete', 'Delete existing records.', 1),
  ('attribute_definition', 'read', '6e1b6ca2-3b7e-58b2-b810-ae8d5aa0eafa', 'Read', 'View records and configuration.', 2),
  ('attribute_definition', 'update', '54957c7f-8d88-58ac-ab91-0219328019be', 'Update', 'Change existing records.', 3),
  ('audit', 'read', '6ae4d4d2-fecf-54c5-8d52-5e3359601dde', 'Read', 'View records and configuration.', 0),
  ('authorization', 'manage', 'b3ddcb5a-f0d7-5792-82a7-cabeb4f2b606', 'Manage', 'Grant roles and change security-sensitive authorization policy.', 0),
  ('contest', 'create', '551244bb-ebdd-5fea-b37c-5577fec5945a', 'Create', 'Create new records.', 0),
  ('contest', 'delete', 'ab230646-073e-5f74-8bf0-b171f4f388d9', 'Delete', 'Delete existing records.', 1),
  ('contest', 'read', '22587dcb-8629-507f-904b-8f13b1da49b3', 'Read', 'View records and configuration.', 2),
  ('contest', 'update', 'eaa2ff56-4ab4-599e-9533-604006ae8637', 'Update', 'Change existing records.', 3),
  ('cultivation_ledger', 'adjust', '1278741d-ed5c-55e9-897a-ad02784805bf', 'Adjust', 'Create a bounded, reasoned manual ledger adjustment.', 0),
  ('cultivation_ledger', 'read', 'b1d7e36a-19d0-508f-9533-74fbfa187509', 'Read', 'View records and configuration.', 1),
  ('cultivation_ledger', 'rebuild', '16bd2c17-62ce-514d-b0cf-ea7caaa17b19', 'Rebuild', 'Reconcile a derived projection from immutable authority.', 2),
  ('cultivation_ledger', 'reverse', '13205fee-2729-52a9-a6ae-bbf95e1799f9', 'Reverse', 'Create an exact compensating ledger entry.', 3),
  ('cultivation_reward_rule', 'publish', '6bf8bf03-f8bc-5aa6-b4b9-31bbf668dcaa', 'Publish', 'Publish an approved immutable revision.', 0),
  ('cultivation_reward_rule', 'read', 'dfa9bfc2-99e0-5c32-bcbd-4909cf6e1724', 'Read', 'View records and configuration.', 1),
  ('difficulty', 'create', '31bc72c2-002e-5b4f-b6a6-5bdd78a5f0da', 'Create', 'Create new records.', 0),
  ('difficulty', 'delete', 'cbef4431-c609-5a22-bf1e-a3bbf2c34fc6', 'Delete', 'Delete existing records.', 1),
  ('difficulty', 'read', 'd5bb5c77-8f13-59cd-bf89-ca9383d64c40', 'Read', 'View records and configuration.', 2),
  ('difficulty', 'update', '9c0191f7-4428-52f1-9a44-6f3c0d540adf', 'Update', 'Change existing records.', 3),
  ('element', 'create', '4ab11d27-77f2-50bb-b519-f02b44f90579', 'Create', 'Create new records.', 0),
  ('element', 'delete', '4c509418-c0c0-5d09-bb88-1b3bcc355761', 'Delete', 'Delete existing records.', 1),
  ('element', 'read', '234e4a24-fa4c-5650-9c45-cfea0d6ed39f', 'Read', 'View records and configuration.', 2),
  ('element', 'update', '19c47435-4bf3-51e5-86e9-4bcf938fe6f8', 'Update', 'Change existing records.', 3),
  ('i18n', 'domain:read', 'b7d72ac5-27db-5eec-a112-655c90b7671a', 'Read translations', 'View translations and language coverage within an authorized domain.', 0),
  ('i18n', 'translation:write', '95e0f165-b977-5141-a557-dcfcf410b45b', 'Manage translations', 'Create, update, or delete translation values within an authorized domain.', 1),
  ('judge', 'read', '1eb7ba94-ab7f-5e32-b841-fa98bd93bb5b', 'Read', 'View records and configuration.', 0),
  ('level', 'create', '853effa1-886c-5473-ab13-ca86feae6295', 'Create', 'Create new records.', 0),
  ('level', 'delete', '62efab5d-1c92-50d1-8b0d-213911a42ed2', 'Delete', 'Delete existing records.', 1),
  ('level', 'read', '54cd3c37-235a-54a2-8623-5aaf7f5e49dc', 'Read', 'View records and configuration.', 2),
  ('level', 'update', '14c1e95e-357f-5489-8a9d-f1c568e30569', 'Update', 'Change existing records.', 3),
  ('material', 'archive', '8caf8c5d-0447-54a8-afe9-cdd859522e52', 'Archive', 'Remove published content from public discovery.', 0),
  ('material', 'create', '09f96589-79ad-5d4a-97de-32e8b591f274', 'Create', 'Create new records.', 1),
  ('material', 'manage', '7016b80c-7176-5e10-a884-1dd677f80479', 'Manage', 'Grant roles and change security-sensitive authorization policy.', 2),
  ('material', 'publish', '929065e1-0bd2-50ca-8fb3-c45cea4ab009', 'Publish', 'Publish an approved immutable revision.', 3),
  ('material', 'read', '7092bde5-ba02-5337-9ed5-44da5d0fcc67', 'Read', 'View records and configuration.', 4),
  ('material', 'rollback', 'c840af0f-2e0c-5e33-9611-fb327e3c1cf0', 'Rollback', 'Republish an earlier immutable revision.', 5),
  ('material', 'update', '3332e109-ad23-55a8-bf32-54b8b1c4c4c6', 'Update', 'Change existing records.', 6),
  ('notification', 'broadcast_all_active', '02762945-aa6c-5be1-b347-dcead72e1379', 'Broadcast to all active users', 'Confirm a notification campaign for every active account.', 0),
  ('notification', 'broadcast_role', '3b314b22-5d0c-5927-807c-bbb1a45f1d37', 'Broadcast by role', 'Confirm a notification campaign for a role and its inherited membership.', 1),
  ('notification', 'compose', 'ec2ff2f4-204a-56d5-934a-8a549b6e2644', 'Compose', 'Create, revise, review, and schedule notification campaigns.', 2),
  ('notification', 'read_delivery', 'cb4ea0b1-b893-5347-98b2-31332688f668', 'Read delivery', 'Inspect recipient-level delivery outcomes and safe failure codes.', 3),
  ('observability', 'read', '9172d4db-dd6e-56d9-add7-e9779186253b', 'Read', 'View records and configuration.', 0),
  ('observability', 'update', '418101e3-834a-51fb-977a-262c875e7bea', 'Update', 'Change existing records.', 1),
  ('operation', 'execute', 'a2a04788-a49d-5fe8-9e76-506c70a4403f', 'Execute', 'Start or control bounded durable operations.', 0),
  ('operation', 'read', 'f5c4f73a-e2be-5db7-9724-a0dab578bca4', 'Read', 'View records and configuration.', 1),
  ('problem', 'create', '8ab3ae44-9117-5bd2-8c1f-179b9abd2118', 'Create', 'Create new records.', 0),
  ('problem', 'delete', '57140e30-d72f-5198-8394-6b360023db55', 'Delete', 'Delete existing records.', 1),
  ('problem', 'read', 'fca53a43-c8eb-5e3e-a9cd-62447ec8a9f4', 'Read', 'View records and configuration.', 2),
  ('problem', 'update', '56017475-73c8-5f40-a46b-820f15a500d1', 'Update', 'Change existing records.', 3),
  ('rank', 'create', '6328097b-fca5-541b-be23-10da97f2b24b', 'Create', 'Create new records.', 0),
  ('rank', 'delete', '4a50ba67-0728-536c-8c69-f254d15a7222', 'Delete', 'Delete existing records.', 1),
  ('rank', 'read', 'ce4a7903-4720-54ab-a9b6-e3d4b264db36', 'Read', 'View records and configuration.', 2),
  ('rank', 'update', '18f5ebf4-46f0-523c-90af-1ed40fbd5e9c', 'Update', 'Change existing records.', 3),
  ('rarity', 'create', '080f06f7-f06f-586e-bca1-d3908a2e7f6c', 'Create', 'Create new records.', 0),
  ('rarity', 'delete', 'a3700793-74b1-5da4-b645-650bc74b22b6', 'Delete', 'Delete existing records.', 1),
  ('rarity', 'read', 'c360379f-27f0-53b7-858d-fd02946f4fc6', 'Read', 'View records and configuration.', 2),
  ('rarity', 'update', '2355bca5-9c97-5ba7-9e72-acf1b6972a0f', 'Update', 'Change existing records.', 3),
  ('role', 'create', '420b63c5-868b-5927-91e5-6e80aa1d9ac0', 'Create', 'Create new records.', 0),
  ('role', 'delete', '3c9d054e-7cea-5dc0-856e-2d5dc2a2baa7', 'Delete', 'Delete existing records.', 1),
  ('role', 'read', '9b946464-e0af-50b5-b712-4dcd5b99cb19', 'Read', 'View records and configuration.', 2),
  ('role', 'update', 'a4959eed-a1f2-529d-98d6-7edb7611fe0c', 'Update', 'Change existing records.', 3),
  ('submission', 'inspect', '85c25e7c-51ce-54be-95fb-4802394c440e', 'Inspect source', 'View security-sensitive source code and bounded judge diagnostics.', 0),
  ('submission', 'read', '14a1ee5f-676d-57f7-8e39-66dec6fcf9a5', 'Read', 'View records and configuration.', 1),
  ('submission', 'update', 'e03380ac-42e4-5eb0-b758-11155b148295', 'Update', 'Change existing records.', 2),
  ('tag', 'create', 'd64932bd-eafa-5c2c-a593-e96e3385feb1', 'Create', 'Create new records.', 0),
  ('tag', 'delete', '7c2653bf-3ded-5b8a-9378-2e4ab7d306ee', 'Delete', 'Delete existing records.', 1),
  ('tag', 'read', 'b4e135e2-f296-5d8d-8b56-0caf8c63ee35', 'Read', 'View records and configuration.', 2),
  ('tag', 'update', 'e587a1f3-81d0-5653-90f4-e599fb3cfc65', 'Update', 'Change existing records.', 3),
  ('trait', 'create', 'f0488998-1ca7-5fc2-8d67-fc675cb137ac', 'Create', 'Create new records.', 0),
  ('trait', 'delete', '0f2f09fa-4199-5bae-8de5-3ccfe1daeb8e', 'Delete', 'Delete existing records.', 1),
  ('trait', 'read', '5a587cd2-8381-5a42-9b6e-d0492bb6c513', 'Read', 'View records and configuration.', 2),
  ('trait', 'update', '0e86bf96-af62-538d-afb9-8f68d2e1760e', 'Update', 'Change existing records.', 3),
  ('user', 'create', '342f234b-44bc-579b-896e-b3db516a5c62', 'Create', 'Create new records.', 0),
  ('user', 'delete', '4ad0975b-a00f-5972-9ccd-05a08c7c9f7d', 'Delete', 'Delete existing records.', 1),
  ('user', 'read', '2849f699-874f-56c5-a64b-5c6cef2dc7b6', 'Read', 'View records and configuration.', 2),
  ('user', 'update', 'ec069faa-a135-5983-be3f-9f210e6e6f41', 'Update', 'Change existing records.', 3),
  ('user_trait', 'read', '9797b7dc-1d1e-5be3-99c4-3cddc5af45f7', 'Read', 'View records and configuration.', 0)
) AS seeded("resource_key", "key", "id", "label", "description", "display_order")
JOIN "authorization_resources" AS resource ON resource."key" = seeded."resource_key"
ON CONFLICT ("resource_id", "key") DO NOTHING;

-- Tenant owner/member definitions are shared by tenant domains. Keep existing
-- IDs when available; these deterministic IDs seed fresh installations only.
INSERT INTO "roles" (
  "id", "created_at", "updated_at", "type", "key", "name", "status", "version"
)
SELECT '80f1159a-9aa9-4baa-bcb3-3397788f1001'::uuid, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP,
       2, 'owner', 'Tông chủ', 'active', 1
WHERE NOT EXISTS (SELECT 1 FROM "roles" WHERE "type" = 2 AND "key" = 'owner');
INSERT INTO "roles" (
  "id", "created_at", "updated_at", "type", "key", "name", "status", "version"
)
SELECT '80f1159a-9aa9-4baa-bcb3-3397788f1002'::uuid, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP,
       2, 'member', 'Đệ tử', 'active', 1
WHERE NOT EXISTS (SELECT 1 FROM "roles" WHERE "type" = 2 AND "key" = 'member');

-- Replace legacy notification storage with the approved inbox model.
-- This closeout is the fresh-schema baseline; campaign state is rebuilt from
-- the current design and no legacy recipients are migrated.
-- inventory:allow-destructive Fresh-schema closeout removes obsolete notification delivery tables.
DROP TABLE IF EXISTS "notification_campaign_confirmations" CASCADE;
-- inventory:allow-destructive Fresh-schema closeout removes obsolete notification delivery tables.
DROP TABLE IF EXISTS "notification_campaign_explicit_users" CASCADE;
-- inventory:allow-destructive Fresh-schema closeout removes obsolete notification delivery tables.
DROP TABLE IF EXISTS "notification_campaign_recipients" CASCADE;
-- inventory:allow-destructive Fresh-schema closeout removes obsolete notification delivery tables.
DROP TABLE IF EXISTS "notification_campaign_revisions" CASCADE;
-- inventory:allow-destructive Fresh-schema closeout removes obsolete notification tables.
DROP TABLE IF EXISTS "notifications" CASCADE;
-- inventory:allow-destructive Fresh-schema closeout removes obsolete notification tables.
DROP TABLE IF EXISTS "notification_preferences" CASCADE;
-- inventory:allow-destructive Fresh-schema closeout removes obsolete notification tables.
DROP TABLE IF EXISTS "notification_inbox_states" CASCADE;
-- inventory:allow-destructive Fresh-schema closeout removes obsolete notification tables.
DROP TABLE IF EXISTS "notification_campaign_stats" CASCADE;
-- inventory:allow-destructive Fresh-schema closeout removes obsolete notification tables.
DROP TABLE IF EXISTS "notification_campaigns" CASCADE;

-- Create "notifications" table
CREATE TABLE "notifications" (
  "id" uuid NOT NULL,
  "version" bigint NOT NULL DEFAULT 1,
  "type" character varying NOT NULL,
  "category" character varying NOT NULL,
  "title_key" character varying NOT NULL,
  "body_key" character varying NOT NULL,
  "params" jsonb NULL,
  "action_path" character varying NULL,
  "source_event_id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL,
  "read_at" timestamptz NULL,
  "user_id" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "notification_params_bound" CHECK (params IS NULL OR octet_length(params::text) <= 16384),
  CONSTRAINT "notification_positive_version" CHECK (version >= 1)
);
-- Create index "notification_user_id_source_event_id_type" to table: "notifications"
CREATE UNIQUE INDEX "notification_user_id_source_event_id_type" ON "notifications" ("user_id", "source_event_id", "type");
-- Create index "notification_user_id_created_at_id" to table: "notifications"
CREATE INDEX "notification_user_id_created_at_id" ON "notifications" ("user_id", "created_at", "id");
-- Create index "notification_user_id_read_at_created_at_id" to table: "notifications"
CREATE INDEX "notification_user_id_read_at_created_at_id" ON "notifications" ("user_id", "read_at", "created_at", "id");
-- Create "notification_campaigns" table
CREATE TABLE "notification_campaigns" (
  "id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "version" bigint NOT NULL DEFAULT 1,
  "tenant_id" uuid NOT NULL,
  "current_version_id" uuid NULL,
  "status" smallint NOT NULL DEFAULT 0,
  "scheduled_for" timestamptz NULL,
  "published_at" timestamptz NULL,
  "created_by" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "notification_campaign_status_range" CHECK (status BETWEEN 0 AND 3)
);
-- Create index "notificationcampaign_tenant_id" to table: "notification_campaigns"
CREATE INDEX "notificationcampaign_tenant_id" ON "notification_campaigns" ("tenant_id");
-- Create index "notificationcampaign_status_scheduled_for_id" to table: "notification_campaigns"
CREATE INDEX "notificationcampaign_status_scheduled_for_id" ON "notification_campaigns" ("status", "scheduled_for", "id");
-- Create index "notificationcampaign_created_by_created_at_id" to table: "notification_campaigns"
CREATE INDEX "notificationcampaign_created_by_created_at_id" ON "notification_campaigns" ("created_by", "created_at", "id");
-- Create "notification_campaign_interactions" table
CREATE TABLE "notification_campaign_interactions" (
  "id" uuid NOT NULL,
  "type" smallint NOT NULL,
  "occurred_at" timestamptz NOT NULL,
  "campaign_id" uuid NOT NULL,
  "user_id" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "notification_campaign_interaction_type" CHECK (type IN (0, 1))
);
-- Create index "notificationcampaigninteraction_campaign_id_user_id_type" to table: "notification_campaign_interactions"
CREATE UNIQUE INDEX "notificationcampaigninteraction_campaign_id_user_id_type" ON "notification_campaign_interactions" ("campaign_id", "user_id", "type");
-- Create index "notificationcampaigninteraction_campaign_id_type_occurred_at_user_id" to table: "notification_campaign_interactions"
CREATE INDEX "notificationcampaigninteraction_campaign_id_type_occurred_at_user_id" ON "notification_campaign_interactions" ("campaign_id", "type", "occurred_at", "user_id");
-- Create "notification_campaign_stats" table
CREATE TABLE "notification_campaign_stats" (
  "campaign_id" uuid NOT NULL,
  "viewer_count" bigint NOT NULL DEFAULT 0,
  "clicker_count" bigint NOT NULL DEFAULT 0,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("campaign_id"),
  CONSTRAINT "notification_campaign_stats_nonnegative" CHECK (viewer_count >= 0 AND clicker_count >= 0)
);
-- Create "notification_campaign_versions" table
CREATE TABLE "notification_campaign_versions" (
  "id" uuid NOT NULL,
  "number" bigint NOT NULL,
  "title" character varying NOT NULL,
  "body_markdown" text NOT NULL,
  "category" character varying NOT NULL,
  "action_path" character varying NULL,
  "audience_kind" smallint NOT NULL,
  "experiment_id" uuid NULL,
  "cohort" smallint NULL,
  "cohort_percent" smallint NULL,
  "render_source_id" uuid NOT NULL,
  "render_source_kind" character varying NOT NULL,
  "normalized_source_checksum" bytea NOT NULL,
  "render_artifact_id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL,
  "campaign_id" uuid NOT NULL,
  "author_id" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "notification_campaign_version_audience_shape" CHECK ((
				audience_kind = 0 AND experiment_id IS NULL AND cohort IS NULL AND cohort_percent IS NULL
			) OR (
				audience_kind = 1 AND experiment_id IS NOT NULL AND cohort IN (0, 1)
				AND cohort_percent BETWEEN 1 AND 99
			)),
  CONSTRAINT "notification_campaign_version_body_bound" CHECK (octet_length(body_markdown) BETWEEN 1 AND 65536),
  CONSTRAINT "notification_campaign_version_checksum_size" CHECK (octet_length(normalized_source_checksum) = 32),
  CONSTRAINT "notification_campaign_version_source_kind" CHECK (render_source_kind = 'notification_campaign_body')
);
-- Create index "notificationcampaignversion_campaign_id_number" to table: "notification_campaign_versions"
CREATE UNIQUE INDEX "notificationcampaignversion_campaign_id_number" ON "notification_campaign_versions" ("campaign_id", "number");
-- Create index "notificationcampaignversion_id_campaign_id" to table: "notification_campaign_versions"
CREATE UNIQUE INDEX "notificationcampaignversion_id_campaign_id" ON "notification_campaign_versions" ("id", "campaign_id");
-- Create index "notificationcampaignversion_campaign_id_created_at_id" to table: "notification_campaign_versions"
CREATE INDEX "notificationcampaignversion_campaign_id_created_at_id" ON "notification_campaign_versions" ("campaign_id", "created_at", "id");
-- Create "notification_inbox_states" table
CREATE TABLE "notification_inbox_states" (
  "user_id" uuid NOT NULL,
  "version" bigint NOT NULL DEFAULT 0,
  "unread_count" bigint NOT NULL DEFAULT 0,
  "campaign_read_through_at" timestamptz NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("user_id"),
  CONSTRAINT "notification_inbox_state_nonnegative" CHECK (version >= 0 AND unread_count >= 0)
);
-- Create index "notificationinboxstate_updated_at_user_id" to table: "notification_inbox_states"
CREATE INDEX "notificationinboxstate_updated_at_user_id" ON "notification_inbox_states" ("updated_at", "user_id");
-- Create "notification_preferences" table
CREATE TABLE "notification_preferences" (
  "id" uuid NOT NULL,
  "version" bigint NOT NULL DEFAULT 1,
  "category" character varying NOT NULL,
  "in_app" boolean NOT NULL DEFAULT true,
  "updated_at" timestamptz NOT NULL,
  "user_id" uuid NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "notification_preference_positive_version" CHECK (version >= 1),
  CONSTRAINT "notification_preference_required_categories" CHECK (category NOT IN ('security', 'authorization', 'operation') OR in_app)
);
-- Create index "notificationpreference_user_id_category" to table: "notification_preferences"
CREATE UNIQUE INDEX "notificationpreference_user_id_category" ON "notification_preferences" ("user_id", "category");

ALTER TABLE "notifications" ADD CONSTRAINT "notifications_users_notifications" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE NO ACTION;
ALTER TABLE "notification_campaigns" ADD
  CONSTRAINT "notification_campaigns_users_created_notification_campaigns" FOREIGN KEY ("created_by") REFERENCES "users" ("id") ON DELETE NO ACTION,
  ADD CONSTRAINT "notification_campaigns_current_version_owner_fkey" FOREIGN KEY ("current_version_id", "id") REFERENCES "notification_campaign_versions" ("id", "campaign_id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "notification_campaign_interactions" ADD
  CONSTRAINT "notification_campaign_interactions_notification_campaigns_interactions" FOREIGN KEY ("campaign_id") REFERENCES "notification_campaigns" ("id") ON DELETE NO ACTION,
  ADD CONSTRAINT "notification_campaign_interactions_users_notification_campaign_interactions" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE NO ACTION;
ALTER TABLE "notification_campaign_stats" ADD CONSTRAINT "notification_campaign_stats_campaign_id_fkey" FOREIGN KEY ("campaign_id") REFERENCES "notification_campaigns" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "notification_campaign_versions" ADD
  CONSTRAINT "notification_campaign_versions_notification_campaigns_versions" FOREIGN KEY ("campaign_id") REFERENCES "notification_campaigns" ("id") ON DELETE NO ACTION,
  ADD CONSTRAINT "notification_campaign_versions_users_notification_campaign_versions" FOREIGN KEY ("author_id") REFERENCES "users" ("id") ON DELETE NO ACTION,
  ADD CONSTRAINT "notification_campaign_versions_render_source_identity_fkey" FOREIGN KEY ("render_source_id", "id", "render_source_kind", "normalized_source_checksum") REFERENCES "content_render_sources" ("id", "owner_content_id", "source_kind", "source_checksum") ON UPDATE NO ACTION ON DELETE NO ACTION,
  ADD CONSTRAINT "notification_campaign_versions_render_artifact_identity_fkey" FOREIGN KEY ("render_artifact_id", "render_source_id", "render_source_kind", "normalized_source_checksum") REFERENCES "content_render_artifacts" ("id", "render_source_id", "render_source_kind", "source_checksum") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "notification_inbox_states" ADD CONSTRAINT "notification_inbox_states_user_id_fkey" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "notification_preferences" ADD CONSTRAINT "notification_preferences_users_notification_preferences" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE NO ACTION;

-- Enforce append-only storage outside Ent.
CREATE FUNCTION "judgify_reject_append_only_mutation"()
RETURNS trigger
LANGUAGE plpgsql
AS $judgify_append_only$
BEGIN
  RAISE EXCEPTION 'table % is append-only', TG_TABLE_NAME
    USING ERRCODE = '55000';
  RETURN NULL;
END;
$judgify_append_only$;

CREATE TRIGGER "audit_logs_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "audit_logs"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "content_render_artifacts_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "content_render_artifacts"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "content_render_sources_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "content_render_sources"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "contest_content_revisions_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "contest_content_revisions"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "cultivation_catalog_revisions_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "cultivation_catalog_revisions"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "judge_worker_capabilities_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "judge_worker_capabilities"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "material_versions_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "material_versions"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "notification_campaign_interactions_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "notification_campaign_interactions"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "notification_campaign_versions_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "notification_campaign_versions"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "operation_batches_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "operation_batches"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "problem_versions_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "problem_versions"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "progression_ledger_entries_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "progression_ledger_entries"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "reward_rule_revisions_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "reward_rule_revisions"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "submission_test_results_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "submission_test_results"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE TRIGGER "trait_effect_revisions_append_only"
BEFORE UPDATE OR DELETE OR TRUNCATE ON "trait_effect_revisions"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_reject_append_only_mutation"();

CREATE FUNCTION "judgify_guard_contest_problem_mutation"()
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
    FROM "contests" WHERE id = OLD.contest_id FOR UPDATE;
    IF NOT FOUND THEN
      RETURN OLD;
    END IF;
    IF parent_status <> 50 OR OLD.snapshot_checksum IS NOT NULL THEN
      RAISE EXCEPTION 'contest problem can only be deleted from a draft contest' USING ERRCODE = '55000';
    END IF;
    RETURN OLD;
  END IF;

  SELECT status_id INTO parent_status
  FROM "contests" WHERE id = NEW.contest_id FOR UPDATE;
  IF NOT FOUND OR parent_status <> 50 THEN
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
BEFORE INSERT OR UPDATE OR DELETE ON "contest_problems"
FOR EACH ROW EXECUTE FUNCTION "judgify_guard_contest_problem_mutation"();

CREATE TRIGGER contest_problems_truncate_guard
BEFORE TRUNCATE ON "contest_problems"
FOR EACH STATEMENT EXECUTE FUNCTION "judgify_guard_contest_problem_mutation"();

CREATE FUNCTION "judgify_guard_command_receipt_mutation"()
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
    RAISE EXCEPTION 'command receipt type % cannot be deleted', OLD.receipt_type USING ERRCODE = '55000';
  END IF;

  IF OLD.receipt_type IN ('operation.control.v1', 'material.command.v1') THEN
    RAISE EXCEPTION 'command receipt type % is append-only', OLD.receipt_type USING ERRCODE = '55000';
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
BEFORE UPDATE OR DELETE ON "command_receipts"
FOR EACH ROW
EXECUTE FUNCTION "judgify_guard_command_receipt_mutation"();

CREATE TRIGGER command_receipts_truncate_guard
BEFORE TRUNCATE ON "command_receipts"
FOR EACH STATEMENT
EXECUTE FUNCTION "judgify_guard_command_receipt_mutation"();

CREATE UNIQUE INDEX command_receipts_refresh_replacement_id_key
ON "command_receipts" ((result_metadata->>'replacement_token_id'))
WHERE receipt_type = 'auth.refresh.v1' AND result_metadata ? 'replacement_token_id';

CREATE UNIQUE INDEX command_receipts_issuance_session_id_key
ON "command_receipts" ((result_metadata->>'session_id'))
WHERE receipt_type = 'auth.session_issuance.v1' AND result_metadata ? 'session_id';

CREATE UNIQUE INDEX command_receipts_issuance_refresh_token_id_key
ON "command_receipts" ((result_metadata->>'refresh_token_id'))
WHERE receipt_type = 'auth.session_issuance.v1' AND result_metadata ? 'refresh_token_id';

CREATE UNIQUE INDEX command_receipts_issuance_trait_offer_id_key
ON "command_receipts" ((result_metadata->>'trait_offer_id'))
WHERE receipt_type = 'auth.session_issuance.v1' AND result_metadata ? 'trait_offer_id';

CREATE FUNCTION "outbox_event_payload_write_guard"() RETURNS trigger
LANGUAGE plpgsql AS $outbox_payload_guard$
BEGIN
  IF NEW.payload_expires_at IS DISTINCT FROM OLD.payload_expires_at THEN
    RAISE EXCEPTION 'outbox payload expiry is immutable';
  END IF;

  IF NEW.payload IS NOT DISTINCT FROM OLD.payload AND
     NEW.payload_erased_at IS NOT DISTINCT FROM OLD.payload_erased_at THEN
    RETURN NEW;
  END IF;

  IF OLD.event_type NOT IN (
       'identity.security_email.password_reset.v1',
       'identity.security_email.recovery_contact_verification.v1'
     ) OR OLD.payload IS NULL OR NEW.payload IS NOT NULL OR
     OLD.payload_erased_at IS NOT NULL OR NEW.payload_erased_at IS NULL OR
     OLD.state NOT IN ('pending', 'leased') OR
     NEW.state NOT IN ('published', 'dead', 'cancelled') OR
     NEW.event_type IS DISTINCT FROM OLD.event_type THEN
    RAISE EXCEPTION 'outbox payload may only be erased on a terminal security-email transition';
  END IF;

  RETURN NEW;
END;
$outbox_payload_guard$;

CREATE TRIGGER outbox_event_payload_write_guard
BEFORE UPDATE OF payload, payload_expires_at, payload_erased_at ON "outbox_events"
FOR EACH ROW EXECUTE FUNCTION "outbox_event_payload_write_guard"();

CREATE VIEW "submission_run_execution" WITH (security_invoker = true) AS
SELECT
  run.id,
  problem.tenant_id,
  run.created_at,
  run.submission_id,
  submission.user_id,
  submission.problem_id,
  run.run_number,
  run.lane,
  run.base_priority,
  run.max_attempts,
  run.origin_cid,
  run.origin_traceparent,
  run.problem_version_id,
  (version.snapshot->>'testset_revision_id')::uuid AS testset_revision_id,
  submission.language,
  profile.runtime_key,
  profile.profile_version AS runtime_profile_version,
  profile.compiler_version,
  profile.runtime_bootstrap_version,
  profile.sandbox_image_digest,
  profile.compile_command_id,
  profile.run_command_id,
  profile.manifest_version AS artifact_manifest_version,
  profile.manifest_checksum AS artifact_manifest_checksum,
  profile.artifact_manifest,
  activation.supervisor_protocol AS supervisor_protocol_version,
  activation.checker_key,
  activation.checker_version,
  version.snapshot->'checker_config' AS checker_config,
  activation.release_id,
  activation.approved_release_manifest_checksum,
  activation.checker_implementation_checksum,
  activation.capability_profile_hash,
  version.snapshot->'reward' AS reward_snapshot,
  reward.checksum AS reward_snapshot_checksum,
  (version.snapshot->'limits'->>'cpu_time_limit_ms')::integer AS cpu_time_limit_ms,
  (version.snapshot->'limits'->>'wall_time_limit_ms')::integer AS wall_time_limit_ms,
  (version.snapshot->'limits'->>'memory_limit_kb')::integer AS memory_limit_kb,
  (version.snapshot->'limits'->>'output_limit_bytes')::integer AS output_limit_bytes,
  (version.snapshot->'limits'->>'process_limit')::integer AS process_limit,
  profile.default_compile_timeout_ms AS compile_cpu_time_limit_ms,
  profile.default_compile_timeout_ms AS compile_wall_time_limit_ms,
  profile.default_compile_timeout_ms
    + (version.snapshot->'limits'->>'wall_time_limit_ms')::integer
      * (version.snapshot->>'test_count')::integer AS total_attempt_wall_time_limit_ms,
  activation.run_execution_protocol,
  run.execution_checksum,
  package.checksum AS test_package_sha256,
  (version.snapshot->>'test_count')::integer AS test_count
FROM submission_runs AS run
JOIN submissions AS submission ON submission.id = run.submission_id
JOIN problems AS problem ON problem.id = submission.problem_id
JOIN problem_versions AS version ON version.id = run.problem_version_id
JOIN runtime_profiles AS profile ON profile.id = run.runtime_profile_id
JOIN activated_judge_capabilities AS activation ON activation.id = run.activated_capability_id
CROSS JOIN LATERAL (
  SELECT decode(string_agg(lpad(to_hex(value::integer), 2, '0'), '' ORDER BY position), 'hex') AS checksum
  FROM jsonb_array_elements_text(version.snapshot->'reward_snapshot_checksum') WITH ORDINALITY AS bytes(value, position)
) AS reward
CROSS JOIN LATERAL (
  SELECT decode(string_agg(lpad(to_hex(value::integer), 2, '0'), '' ORDER BY position), 'hex') AS checksum
  FROM jsonb_array_elements_text(version.snapshot->'test_package_sha256') WITH ORDINALITY AS bytes(value, position)
) AS package;

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'judgify_api') THEN
    GRANT SELECT ON TABLE "submission_run_execution" TO judgify_api;
  END IF;
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'judgify_worker') THEN
    GRANT SELECT ON TABLE "submission_run_execution" TO judgify_worker;
  END IF;
END;
$$;

-- Keep runtime roles from mutating append-only records.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'judgify_api') THEN
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "audit_logs" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "content_render_artifacts" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "content_render_sources" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "contest_content_revisions" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "cultivation_catalog_revisions" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "judge_worker_capabilities" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "material_versions" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "notification_campaign_interactions" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "notification_campaign_versions" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "operation_batches" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "problem_versions" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "progression_ledger_entries" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "reward_rule_revisions" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "submission_test_results" FROM judgify_api;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "trait_effect_revisions" FROM judgify_api;
  END IF;
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'judgify_worker') THEN
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "audit_logs" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "content_render_artifacts" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "content_render_sources" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "contest_content_revisions" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "cultivation_catalog_revisions" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "judge_worker_capabilities" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "material_versions" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "notification_campaign_interactions" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "notification_campaign_versions" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "operation_batches" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "problem_versions" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "progression_ledger_entries" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "reward_rule_revisions" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "submission_test_results" FROM judgify_worker;
    REVOKE UPDATE, DELETE, TRUNCATE ON TABLE "trait_effect_revisions" FROM judgify_worker;
  END IF;
END;
$$;

-- Keep runtime roles from truncating command receipts.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'judgify_api') THEN
    REVOKE TRUNCATE ON TABLE "command_receipts" FROM judgify_api;
  END IF;
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'judgify_worker') THEN
    REVOKE TRUNCATE ON TABLE "command_receipts" FROM judgify_worker;
  END IF;
END;
$$;
