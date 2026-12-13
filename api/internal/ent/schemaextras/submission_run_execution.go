package schemaextras

import "fmt"

// SubmissionRunExecutionViewDDL emits the read-only execution projection used
// by the worker. All durable state remains in submissions, versions, runtime
// profiles, activated capabilities, and submission runs.
func SubmissionRunExecutionViewDDL(schema string) (string, error) {
	if schema != "" && !postgresIdentifierPattern.MatchString(schema) {
		return "", fmt.Errorf("schema extras: invalid PostgreSQL schema identifier")
	}
	return fmt.Sprintf(`CREATE VIEW %s WITH (security_invoker = true) AS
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
    GRANT SELECT ON TABLE %s TO judgify_api;
  END IF;
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'judgify_worker') THEN
    GRANT SELECT ON TABLE %s TO judgify_worker;
  END IF;
END;
$$;`, qualify(schema, "submission_run_execution"), qualify(schema, "submission_run_execution"), qualify(schema, "submission_run_execution")), nil
}
