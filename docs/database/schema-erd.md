# Judgify database ERD

> Current application schema reconstructed from the checked-in SQL migrations through `20261128000100_unified_oauth_flow.sql`.

| Inventory | Count |
| --- | ---: |
| Tables | 124 |
| Columns | 1697 |
| Declared foreign-key constraints | 226 |

## How to read this file

- The complete overview lists every table and declared foreign key, with primary-key fields shown to keep it compact.
- The detail diagrams split all tables into functional areas and list every column, its PostgreSQL type, and key annotations.
- Cross-area relationships appear in the complete overview. In a detail diagram, an `FK` column may reference a table in another section.
- `PK`, `FK`, and `UK` mean primary key, foreign key, and single-column non-partial unique key. Relationship labels show referencing columns; long composite keys are shortened in labels, while their full fields remain listed in the entity.
- `command_receipts` is intentionally polymorphic and has no domain foreign keys; `outbox_events` remains a separate delivery store.
- Defaults, check constraints, and ordinary index definitions are omitted. Composite unique constraints are not expanded as separate attributes.
- This is migration-derived, not a live database inspection. It includes the later `password_reset_tokens.proof_format` column. Atlas bookkeeping and extension-owned tables are outside the application migration schema.

## Source migrations

- [`20261101132638_init.sql`](../../api/migration/20261101132638_init.sql)
- [`20261101140000_create_i18n_translations.sql`](../../api/migration/20261101140000_create_i18n_translations.sql)
- [`20261102000000_seed_catalog.sql`](../../api/migration/20261102000000_seed_catalog.sql) (seed data only)
- [`20261114000100_seed_catalog_translations.sql`](../../api/migration/20261114000100_seed_catalog_translations.sql) (seed data only)
- [`20261124000000_identity_mfa.sql`](../../api/migration/20261124000000_identity_mfa.sql)
- [`20261124000001_password_reset_email_code.sql`](../../api/migration/20261124000001_password_reset_email_code.sql)
- [`20261128000000_unified_command_receipts.sql`](../../api/migration/20261128000000_unified_command_receipts.sql)
- [`20261128000100_unified_oauth_flow.sql`](../../api/migration/20261128000100_unified_oauth_flow.sql)

## Complete relationship overview

```mermaid
erDiagram
    activated_judge_capabilities {
        uuid id PK
    }
    attribute_definition_revisions {
        uuid id PK
    }
    attribute_definitions {
        uuid id PK
    }
    audit_logs {
        uuid id PK
    }
    auth_mfa_challenges {
        uuid id PK
    }
    auth_mfa_recovery_codes {
        uuid id PK
    }
    auth_refresh_tokens {
        uuid id PK
    }
    command_receipts {
        uuid id PK
    }
    auth_sessions {
        uuid id PK
    }
    authorization_actions {
        uuid id PK
    }
    authorization_resources {
        uuid id PK
    }
    authorization_states {
        varchar id PK
    }
    casbin_rules {
        int8 id PK
    }
    checker_profiles {
        uuid id PK
    }
    content_render_artifacts {
        uuid id PK
    }
    content_render_sources {
        uuid id PK
    }
    contest_announcements {
        uuid id PK
    }
    contest_clarifications {
        uuid id PK
    }
    contest_content_commands {
        uuid id PK
    }
    contest_content_revisions {
        uuid id PK
    }
    contest_draft_problems {
        uuid id PK
    }
    contest_problem_results {
        uuid id PK
    }
    contest_problems {
        uuid id PK
    }
    contest_rating_results {
        uuid id PK
    }
    contest_rating_runs {
        uuid id PK
    }
    contest_registration_transitions {
        uuid id PK
    }
    contest_registrations {
        uuid id PK
    }
    contest_scoring_attempts {
        uuid id PK
    }
    contest_standings {
        uuid id PK
    }
    contest_transitions {
        uuid id PK
    }
    contest_user_ratings {
        uuid id PK
    }
    contests {
        uuid id PK
    }
    credentials {
        uuid id PK
    }
    cultivation_catalog_revisions {
        uuid id PK
    }
    cultivation_ranking_privacy_changes {
        uuid id PK
    }
    cultivation_ranking_projections {
        uuid id PK
    }
    cultivation_ranking_states {
        uuid id PK
    }
    difficulties {
        uuid id PK
    }
    difficulty_revisions {
        uuid id PK
    }
    element_revisions {
        uuid id PK
    }
    elements {
        uuid id PK
    }
    federated_identities {
        uuid id PK
    }
    i18n_translations {
        int8 id PK
    }
    judge_attempts {
        uuid id PK
    }
    mq_inbox {
        int8 id PK
    }
    judge_specs {
        uuid id PK
    }
    judge_test_results {
        uuid id PK
    }
    judge_worker_capabilities {
        uuid id PK
    }
    judge_worker_instances {
        uuid id PK
    }
    levels {
        uuid id PK
    }
    material_categories {
        uuid id PK
    }
    material_revision_tags {
        int8 id PK
    }
    material_revisions {
        uuid id PK
    }
    material_slugs {
        uuid id PK
    }
    material_tags {
        uuid material_id PK
        uuid tag_id PK
    }
    material_view_dailies {
        uuid id PK
    }
    materials {
        uuid id PK
    }
    notification_campaign_confirmations {
        uuid id PK
    }
    notification_campaign_explicit_users {
        uuid id PK
    }
    notification_campaign_recipients {
        uuid id PK
    }
    notification_campaign_revisions {
        uuid id PK
    }
    notification_campaigns {
        uuid id PK
    }
    notification_inbox_states {
        uuid user_id PK
    }
    notification_preferences {
        uuid id PK
    }
    notifications {
        uuid id PK
    }
    oauth_flows {
        uuid id PK
    }
    onboarding_trait_offer_talents {
        int8 id PK
    }
    onboarding_trait_offers {
        uuid id PK
    }
    operation_batches {
        uuid id PK
    }
    operations {
        uuid id PK
    }
    outbox_events {
        uuid id PK
    }
    password_reset_tokens {
        uuid id PK
    }
    problem_revisions {
        uuid id PK
    }
    problem_tags {
        uuid problem_id PK
        uuid tag_id PK
    }
    problems {
        uuid id PK
    }
    profile_schema_states {
        uuid id PK
    }
    progression_ledger_entries {
        uuid id PK
    }
    ranks {
        uuid id PK
    }
    rarities {
        uuid id PK
    }
    rating_histories {
        uuid id PK
    }
    rating_projection_generations {
        uuid id PK
    }
    rating_run_chain_entries {
        uuid id PK
    }
    rating_run_chains {
        uuid id PK
    }
    rating_sequence_slots {
        uuid id PK
    }
    rating_states {
        varchar id PK
    }
    realtime_cursor_states {
        varchar id PK
    }
    realtime_events {
        uuid id PK
    }
    recovery_contact_verification_tokens {
        uuid id PK
    }
    reward_rule_revisions {
        uuid id PK
    }
    roles {
        uuid id PK
    }
    runtime_profiles {
        uuid id PK
    }
    security_email_deliveries {
        uuid id PK
    }
    solve_reward_cursors {
        uuid id PK
    }
    solve_reward_processed_transitions {
        uuid id PK
    }
    submission_judgements {
        uuid id PK
    }
    submissions {
        uuid id PK
    }
    tag_elements {
        uuid tag_id PK
        uuid element_id PK
    }
    tag_revision_elements {
        uuid id PK
    }
    tag_revisions {
        uuid id PK
    }
    tags {
        uuid id PK
    }
    tenant_invitations {
        uuid id PK
    }
    tenant_memberships {
        uuid id PK
    }
    tenant_roles {
        uuid id PK
    }
    tenants {
        uuid id PK
    }
    test_assets {
        uuid id PK
    }
    test_cases {
        uuid id PK
    }
    testcase_groups {
        uuid id PK
    }
    testcase_revisions {
        uuid id PK
    }
    testset_revisions {
        uuid id PK
    }
    trait_effect_revisions {
        uuid id PK
    }
    traits {
        uuid id PK
    }
    user_attribute_values {
        uuid id PK
    }
    user_difficulty_stats {
        uuid id PK
    }
    user_element_exps {
        uuid id PK
    }
    user_problem_solve_transitions {
        uuid id PK
    }
    user_problem_solves {
        uuid id PK
    }
    user_recovery_contacts {
        uuid id PK
    }
    user_reward_profile_revisions {
        uuid id PK
    }
    user_reward_profile_traits {
        uuid id PK
    }
    user_solved_problems {
        uuid id PK
    }
    user_stats {
        uuid id PK
    }
    user_tag_stats {
        uuid id PK
    }
    user_traits {
        uuid id PK
    }
    users {
        uuid id PK
    }
    judge_worker_capabilities ||--o{ activated_judge_capabilities : proof_evidence_id+proof_worker_instance_id+18 more
    attribute_definitions ||--o{ attribute_definition_revisions : definition_id
    attribute_definition_revisions o|--o{ attribute_definitions : active_revision_id
    attribute_definition_revisions o|--o{ attribute_definitions : draft_revision_id
    tenants o|--o{ audit_logs : tenant_id
    users ||--o{ auth_mfa_challenges : user_id
    credentials ||--o{ auth_mfa_challenges : credential_id
    users ||--o{ auth_mfa_recovery_codes : user_id
    credentials ||--o{ auth_mfa_recovery_codes : credential_id
    auth_refresh_tokens o|--o{ auth_refresh_tokens : parent_id
    auth_refresh_tokens o|--o{ auth_refresh_tokens : replaced_by_id
    auth_sessions ||--o{ auth_refresh_tokens : session_id
    users ||--o{ auth_sessions : user_id
    authorization_resources ||--o{ authorization_actions : resource_id
    users o|--o{ authorization_states : updated_by
    content_render_sources ||--o{ content_render_artifacts : render_source_id
    content_render_sources ||--o{ content_render_artifacts : render_source_id+render_source_kind+1 more
    contests ||--o{ contest_announcements : contest_id
    content_render_artifacts ||--o{ contest_announcements : current_draft_render_artifact_id+current_draft_render_source_id+2 more
    contest_content_revisions ||--o| contest_announcements : current_draft_revision_id+current_draft_owner_type+5 more
    content_render_artifacts o|--o{ contest_announcements : published_render_artifact_id+published_render_source_id+2 more
    contest_content_revisions o|--o| contest_announcements : published_revision_id+published_owner_type+5 more
    content_render_artifacts o|--o{ contest_clarifications : current_answer_render_artifact_id+current_answer_render_source_id+2 more
    contest_content_revisions o|--o| contest_clarifications : current_answer_revision_id+current_answer_owner_type+5 more
    contest_problems o|--o{ contest_clarifications : contest_problem_id+contest_id
    contest_problems o|--o{ contest_clarifications : contest_problem_id
    contests ||--o{ contest_clarifications : contest_id
    content_render_artifacts o|--o{ contest_clarifications : current_public_question_render_artifact_id+current_public_question_render_source_id+2 more
    contest_content_revisions o|--o| contest_clarifications : current_public_question_revision_id+current_public_question_owner_type+5 more
    content_render_artifacts ||--o{ contest_clarifications : question_render_artifact_id+question_render_source_id+2 more
    contest_content_revisions ||--o| contest_clarifications : question_revision_id+question_owner_type+5 more
    users ||--o{ contest_clarifications : requester_id
    contests ||--o{ contest_content_commands : contest_id
    users ||--o{ contest_content_commands : actor_user_id
    content_render_artifacts ||--o| contest_content_revisions : render_artifact_id+render_source_id+2 more
    content_render_sources ||--o| contest_content_revisions : render_source_id+id+2 more
    users ||--o{ contest_content_revisions : author_id
    contests ||--o{ contest_draft_problems : contest_id
    problems ||--o{ contest_draft_problems : problem_id
    contest_problems ||--o{ contest_problem_results : contest_problem_id
    contests ||--o{ contest_problem_results : contest_id
    problems ||--o{ contest_problem_results : problem_id
    submissions o|--o{ contest_problem_results : last_scoring_submission_id
    users ||--o{ contest_problem_results : user_id
    contests ||--o{ contest_problems : contest_id
    problem_revisions ||--o{ contest_problems : problem_revision_id+problem_id+1 more
    problem_revisions ||--o{ contest_problems : problem_revision_id
    problems ||--o{ contest_problems : problem_id
    testset_revisions ||--o{ contest_problems : testset_revision_id+problem_id
    testset_revisions ||--o{ contest_problems : testset_revision_id
    contest_rating_runs ||--o{ contest_rating_results : rating_run_id
    users ||--o{ contest_rating_results : user_id
    contests ||--o{ contest_rating_runs : contest_id
    rating_sequence_slots ||--o{ contest_rating_runs : rating_sequence_slot_id
    contest_registrations ||--o{ contest_registration_transitions : registration_id
    contest_registrations ||--o{ contest_registration_transitions : registration_id+contest_id+1 more
    contests ||--o{ contest_registrations : contest_id
    users ||--o{ contest_registrations : user_id
    contest_problems ||--o{ contest_scoring_attempts : contest_problem_id
    contests ||--o{ contest_scoring_attempts : contest_id
    problems ||--o{ contest_scoring_attempts : problem_id
    submissions ||--o| contest_scoring_attempts : submission_id
    users ||--o{ contest_scoring_attempts : user_id
    contests ||--o{ contest_standings : contest_id
    users ||--o{ contest_standings : user_id
    contests ||--o{ contest_transitions : contest_id
    rating_projection_generations ||--o{ contest_user_ratings : projection_generation_id
    users ||--o{ contest_user_ratings : user_id
    users ||--o{ contests : author_id
    users ||--o{ credentials : user_id
    users ||--o{ cultivation_ranking_projections : user_id
    difficulties ||--o{ difficulty_revisions : difficulty_id
    elements ||--o{ element_revisions : element_id
    users ||--o{ federated_identities : user_id
    judge_specs ||--o{ judge_attempts : judge_spec_id+runtime_profile_version+5 more
    judge_specs ||--o{ judge_attempts : job_id+submission_id+generation+judge_spec_id
    judge_worker_instances ||--o{ judge_attempts : worker_id+worker_boot_id
    problem_revisions ||--o{ judge_specs : problem_revision_id+problem_id+1 more
    submissions ||--o{ judge_specs : submission_id+user_id+1 more
    testset_revisions ||--o{ judge_specs : testset_revision_id+problem_id
    judge_attempts ||--o{ judge_test_results : attempt_id+judge_spec_id
    testcase_groups ||--o{ judge_test_results : group_id+testset_revision_id+2 more
    judge_specs ||--o{ judge_test_results : judge_spec_id+testset_revision_id
    testcase_revisions ||--o{ judge_test_results : testcase_revision_id+testset_revision_id+5 more
    judge_worker_instances ||--o{ judge_worker_capabilities : worker_instance_id+boot_id
    material_revisions ||--o{ material_revision_tags : revision_id
    tags ||--o{ material_revision_tags : tag_id
    difficulties ||--o{ material_revisions : difficulty_id
    material_categories ||--o{ material_revisions : category_id
    materials ||--o{ material_revisions : material_id
    content_render_artifacts ||--o| material_revisions : render_artifact_id+render_source_id+2 more
    content_render_sources ||--o| material_revisions : render_source_id+id+2 more
    users ||--o{ material_revisions : author_id
    materials ||--o{ material_slugs : material_id
    materials ||--o{ material_tags : material_id
    tags ||--o{ material_tags : tag_id
    materials ||--o{ material_view_dailies : material_id
    material_revisions o|--o{ materials : current_draft_revision_id+id
    material_slugs o|--o| materials : current_slug_id+id+1 more
    difficulties o|--o{ materials : difficulty_id
    material_categories o|--o{ materials : category_id
    content_render_artifacts o|--o{ materials : published_render_artifact_id+published_render_source_id+2 more
    material_revisions o|--o| materials : published_revision_id+id
    material_revisions o|--o{ materials : published_revision_id+published_render_source_id+2 more
    users ||--o{ materials : author_id
    notification_campaigns ||--o{ notification_campaign_confirmations : campaign_id
    notification_campaign_revisions ||--o{ notification_campaign_explicit_users : campaign_revision_id
    users ||--o{ notification_campaign_explicit_users : user_id
    notification_campaign_revisions ||--o{ notification_campaign_recipients : campaign_revision_id
    notification_campaigns ||--o{ notification_campaign_recipients : campaign_id
    notifications o|--o| notification_campaign_recipients : notification_id
    users ||--o{ notification_campaign_recipients : user_id
    notification_campaigns ||--o{ notification_campaign_revisions : campaign_id
    users ||--o{ notification_campaign_revisions : author_id
    users ||--o{ notification_campaigns : created_by
    users ||--o{ notification_preferences : user_id
    notification_campaign_revisions o|--o{ notifications : campaign_revision_id
    users ||--o{ notifications : user_id
    auth_sessions o|--o{ oauth_flows : session_id
    users o|--o{ oauth_flows : bound_user_id
    onboarding_trait_offers ||--o{ onboarding_trait_offer_talents : offer_id
    traits ||--o{ onboarding_trait_offer_talents : trait_id
    cultivation_catalog_revisions ||--o{ onboarding_trait_offers : catalog_revision_id
    users o|--o{ onboarding_trait_offers : consumed_by_user_id
    operations ||--o{ operation_batches : operation_id
    tenants o|--o{ outbox_events : tenant_id
    user_recovery_contacts ||--o{ password_reset_tokens : contact_id
    users ||--o{ password_reset_tokens : user_id
    difficulty_revisions ||--o{ problem_revisions : difficulty_id+difficulty_revision
    problems o|--o{ problem_revisions : problem_id+element_mapping_id
    problems ||--o{ problem_revisions : problem_id
    content_render_sources ||--o| problem_revisions : render_source_id+id+2 more
    problems ||--o{ problem_revisions : problem_id+tag_mapping_id
    testset_revisions ||--o{ problem_revisions : testset_revision_id+problem_id
    testset_revisions ||--o{ problem_revisions : testset_revision_id
    problems ||--o{ problem_tags : problem_id
    tags ||--o{ problem_tags : tag_id
    difficulties ||--o{ problems : difficulty_id
    content_render_artifacts o|--o{ problems : draft_render_artifact_id+draft_render_source_id+2 more
    problem_revisions o|--o{ problems : draft_revision_id+id
    problem_revisions o|--o{ problems : draft_revision_id+draft_render_source_id+2 more
    content_render_artifacts o|--o{ problems : published_render_artifact_id+published_render_source_id+2 more
    problem_revisions o|--o{ problems : published_revision_id+id
    problem_revisions o|--o{ problems : published_revision_id+published_render_source_id+2 more
    users ||--o{ problems : author_id
    progression_ledger_entries o|--o| progression_ledger_entries : reversed_entry_id
    reward_rule_revisions o|--o{ progression_ledger_entries : reward_rule_revision_id
    user_reward_profile_revisions o|--o{ progression_ledger_entries : reward_profile_revision_id
    contest_rating_runs o|--o{ rating_histories : rating_run_id
    contests ||--o{ rating_histories : contest_id
    users ||--o{ rating_histories : user_id
    contest_rating_runs ||--o{ rating_run_chain_entries : rating_run_id
    rating_run_chains ||--o{ rating_run_chain_entries : chain_id
    contests ||--o{ rating_sequence_slots : contest_id
    rating_projection_generations ||--o{ rating_states : active_projection_generation_id
    rating_run_chains ||--o{ rating_states : active_run_chain_id
    user_recovery_contacts ||--o{ recovery_contact_verification_tokens : contact_id
    password_reset_tokens o|--o{ security_email_deliveries : password_reset_token_id
    recovery_contact_verification_tokens o|--o{ security_email_deliveries : verification_token_id
    judge_specs ||--o{ submission_judgements : judge_spec_id+submission_id+14 more
    judge_attempts o|--o{ submission_judgements : winning_attempt_id+submission_id+2 more
    submission_judgements o|--o{ submissions : active_judgement_id+id+2 more
    contest_problems o|--o{ submissions : contest_problem_id+contest_id+1 more
    contests o|--o{ submissions : contest_id
    problems ||--o{ submissions : problem_id
    users ||--o{ submissions : user_id
    elements ||--o{ tag_elements : element_id
    tags ||--o{ tag_elements : tag_id
    element_revisions ||--o{ tag_revision_elements : element_id+element_revision
    elements ||--o{ tag_revision_elements : element_id
    tag_revisions ||--o{ tag_revision_elements : tag_revision_id
    tags ||--o{ tag_revisions : tag_id
    tenants ||--o{ tenant_invitations : tenant_id
    users ||--o{ tenant_invitations : invited_by
    users ||--o{ tenant_invitations : invited_user_id
    tenants ||--o{ tenant_memberships : tenant_id
    users ||--o{ tenant_memberships : user_id
    tenants ||--o{ tenant_roles : tenant_id
    problems ||--o{ test_cases : problem_id
    testset_revisions ||--o{ testcase_groups : testset_revision_id
    testcase_groups ||--o{ testcase_revisions : group_id+testset_revision_id+2 more
    test_assets ||--o{ testcase_revisions : expected_asset_id
    test_assets ||--o{ testcase_revisions : input_asset_id
    test_cases ||--o{ testcase_revisions : test_case_id+problem_id
    test_cases ||--o{ testcase_revisions : test_case_id
    testcase_groups ||--o{ testcase_revisions : group_id
    testset_revisions ||--o{ testcase_revisions : testset_revision_id+problem_id
    testset_revisions ||--o{ testcase_revisions : testset_revision_id
    problems ||--o{ testset_revisions : problem_id
    traits ||--o{ trait_effect_revisions : trait_id
    rarities ||--o{ traits : rarity_id
    attribute_definition_revisions ||--o{ user_attribute_values : source_revision_id
    attribute_definition_revisions ||--o{ user_attribute_values : definition_revision_id
    attribute_definitions ||--o{ user_attribute_values : attribute_id
    attribute_definition_revisions ||--o{ user_attribute_values : definition_revision_id+attribute_id
    attribute_definition_revisions ||--o{ user_attribute_values : source_revision_id+attribute_id
    users ||--o{ user_attribute_values : user_id
    difficulties ||--o{ user_difficulty_stats : difficulty_id
    users ||--o{ user_difficulty_stats : user_id
    elements ||--o{ user_element_exps : element_id
    users ||--o{ user_element_exps : user_id
    user_problem_solve_transitions o|--o{ user_problem_solve_transitions : from_reward_grant_source_id+solve_id
    user_problem_solve_transitions o|--o{ user_problem_solve_transitions : to_reward_grant_source_id+solve_id
    submission_judgements o|--o{ user_problem_solve_transitions : from_judgement_id+from_submission_id+3 more
    user_problem_solves ||--o{ user_problem_solve_transitions : solve_id+user_id+1 more
    submission_judgements o|--o{ user_problem_solve_transitions : to_judgement_id+to_submission_id+3 more
    submission_judgements o|--o{ user_problem_solves : active_judgement_id+active_submission_id+3 more
    submissions o|--o{ user_problem_solves : active_submission_id+user_id+1 more
    user_problem_solve_transitions o|--o{ user_problem_solves : active_reward_transition_id+id+1 more
    problems ||--o{ user_problem_solves : problem_id
    users ||--o{ user_problem_solves : user_id
    federated_identities o|--o| user_recovery_contacts : source_federated_identity_id
    users ||--o{ user_recovery_contacts : user_id
    onboarding_trait_offers o|--o| user_reward_profile_revisions : source_offer_id
    users ||--o{ user_reward_profile_revisions : user_id
    trait_effect_revisions ||--o{ user_reward_profile_traits : trait_effect_revision_id
    traits ||--o{ user_reward_profile_traits : trait_id
    user_reward_profile_revisions ||--o{ user_reward_profile_traits : profile_revision_id
    problems ||--o{ user_solved_problems : problem_id
    users ||--o{ user_solved_problems : user_id
    users ||--o{ user_stats : user_id
    tags ||--o{ user_tag_stats : tag_id
    users ||--o{ user_tag_stats : user_id
    traits ||--o{ user_traits : trait_id
    users ||--o{ user_traits : user_id
```

## Identity and authentication

```mermaid
erDiagram
    auth_mfa_challenges {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid user_id FK
    uuid credential_id FK
    int8 credential_generation
    int8 user_security_version
    varchar purpose
    uuid request_or_ticket_id
    uuid pre_session_id
    uuid idempotency_key
    bytea request_fingerprint
    varchar user_agent
    bytea ip_hash
    timestamptz expires_at
    timestamptz consumed_at
    }
    auth_mfa_recovery_codes {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid user_id FK
    uuid credential_id FK
    int8 credential_generation
    bytea code_digest
    timestamptz used_at
    }
    auth_refresh_tokens {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    bytea token_hash UK
    varchar status
    timestamptz issued_at
    timestamptz expires_at
    timestamptz consumed_at
    timestamptz revoked_at
    uuid parent_id FK
    uuid replaced_by_id FK
    uuid session_id FK
    }
    auth_sessions {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid family_id
    varchar status
    int8 user_security_version
    timestamptz last_seen_at
    timestamptz last_reauthenticated_at
    timestamptz idle_expires_at
    timestamptz absolute_expires_at
    timestamptz revoked_at
    varchar revoke_reason
    bytea ip_hash
    varchar user_agent
    varchar created_cid
    uuid user_id FK
    }
    credentials {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    varchar type
    jsonb credential_data
    int8 version
    bool active
    timestamptz last_used_at
    uuid user_id FK
    }
    federated_identities {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    varchar provider
    varchar provider_subject
    varchar display_name
    varchar avatar_url
    timestamptz last_authenticated_at
    uuid user_id FK
    }
    oauth_flows {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar provider
    varchar purpose
    bytea state_hash UK
    uuid pre_session_id
    varchar redirect_uri
    bytea pkce_verifier_ciphertext
    varchar key_id
    uuid completion_ticket_id
    bytea ticket_hash
    varchar provider_subject
    bytea provider_profile_ciphertext
    uuid bound_user_id FK
    timestamptz completion_expires_at
    timestamptz completion_consumed_at
    varchar status
    timestamptz expires_at
    timestamptz consumed_at
    uuid session_id FK
    }
    password_reset_tokens {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    int8 contact_version
    int8 user_security_version
    varchar hash_key_id
    bytea token_hash
    varchar status
    timestamptz expires_at
    timestamptz consumed_at
    timestamptz superseded_at
    int8 attempt_count
    timestamptz last_attempt_at
    uuid user_id FK
    uuid contact_id FK
    varchar proof_format
    }
    recovery_contact_verification_tokens {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    int8 contact_version
    varchar hash_key_id
    bytea token_hash
    varchar purpose
    varchar status
    timestamptz expires_at
    timestamptz consumed_at
    timestamptz superseded_at
    int8 attempt_count
    timestamptz last_attempt_at
    uuid contact_id FK
    }
    user_recovery_contacts {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar kind
    varchar purpose
    bytea lookup_hash
    bytea fingerprint_hash
    bytea address_ciphertext
    varchar key_id
    varchar status
    int8 version
    timestamptz verified_at
    timestamptz revoked_at
    uuid replaced_contact_id
    uuid source_federated_identity_id FK, UK
    uuid user_id FK
    }
    users {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    varchar username UK
    varchar status
    int8 security_version
    varchar profile_visibility
    int8 profile_visibility_version
    timestamptz profile_visibility_updated_at
    timestamptz suspended_at
    varchar suspension_reason
    }
    users ||--o{ auth_mfa_challenges : user_id
    credentials ||--o{ auth_mfa_challenges : credential_id
    users ||--o{ auth_mfa_recovery_codes : user_id
    credentials ||--o{ auth_mfa_recovery_codes : credential_id
    auth_refresh_tokens o|--o{ auth_refresh_tokens : parent_id
    auth_refresh_tokens o|--o{ auth_refresh_tokens : replaced_by_id
    auth_sessions ||--o{ auth_refresh_tokens : session_id
    users ||--o{ auth_sessions : user_id
    users ||--o{ credentials : user_id
    users ||--o{ federated_identities : user_id
    auth_sessions o|--o{ oauth_flows : session_id
    users o|--o{ oauth_flows : bound_user_id
    user_recovery_contacts ||--o{ password_reset_tokens : contact_id
    users ||--o{ password_reset_tokens : user_id
    user_recovery_contacts ||--o{ recovery_contact_verification_tokens : contact_id
    federated_identities o|--o| user_recovery_contacts : source_federated_identity_id
    users ||--o{ user_recovery_contacts : user_id
```

## Tenancy and authorization

```mermaid
erDiagram
    authorization_actions {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar key
    varchar label
    varchar description
    int8 display_order
    int8 catalog_revision
    uuid resource_id FK
    }
    authorization_resources {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar key UK
    varchar label
    varchar description
    int8 display_order
    int8 catalog_revision
    }
    authorization_states {
    varchar id PK, UK
    timestamptz created_at
    timestamptz updated_at
    int8 desired_revision
    uuid updated_by FK
    }
    casbin_rules {
    int8 id PK, UK
    varchar ptype
    varchar v0
    varchar v1
    varchar v2
    varchar v3
    varchar v4
    varchar v5
    }
    roles {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    varchar key UK
    varchar name
    varchar description
    bool is_system
    varchar status
    int8 version
    }
    tenant_invitations {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar status
    timestamptz expires_at
    timestamptz responded_at
    uuid tenant_id FK
    uuid invited_user_id FK
    uuid invited_by FK
    }
    tenant_memberships {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar status
    timestamptz joined_at
    timestamptz left_at
    uuid tenant_id FK
    uuid user_id FK
    }
    tenant_roles {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar key
    varchar name
    varchar description
    bool is_system
    varchar status
    uuid tenant_id FK
    }
    tenants {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar name
    varchar slug UK
    varchar status
    timestamptz name_changed_at
    }
    authorization_resources ||--o{ authorization_actions : resource_id
    tenants ||--o{ tenant_invitations : tenant_id
    tenants ||--o{ tenant_memberships : tenant_id
    tenants ||--o{ tenant_roles : tenant_id
```

## Profile and attributes

```mermaid
erDiagram
    attribute_definition_revisions {
    uuid id PK, UK
    uuid tenant_id
    int8 revision
    varchar data_type
    varchar label
    varchar description
    varchar visibility
    bool user_editable
    int8 display_order
    jsonb validation
    uuid created_by
    timestamptz created_at
    uuid definition_id FK
    }
    attribute_definitions {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    uuid tenant_id
    varchar key
    varchar kind
    bool required_on_onboarding
    varchar status
    int8 version
    uuid draft_revision_id FK
    uuid active_revision_id FK
    }
    onboarding_trait_offer_talents {
    int8 id PK, UK
    uuid tenant_id
    int8 trait_revision
    int8 display_order
    uuid offer_id FK
    uuid trait_id FK
    }
    onboarding_trait_offers {
    uuid id PK, UK
    uuid tenant_id
    uuid pre_session_id
    uuid idempotency_key
    int8 offer_sequence
    varchar algorithm_version
    uuid root_bone_trait_id
    int8 root_bone_trait_revision
    bytea offer_checksum
    varchar status
    timestamptz issued_at
    timestamptz expires_at
    timestamptz consumed_at
    uuid catalog_revision_id FK
    uuid consumed_by_user_id FK
    }
    profile_schema_states {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    varchar key
    int8 revision
    }
    user_attribute_values {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    uuid tenant_id
    jsonb canonical_value
    int8 source_value_version
    int8 version
    text value
    uuid attribute_id FK
    uuid definition_revision_id FK
    uuid source_revision_id FK
    uuid user_id FK
    }
    attribute_definitions ||--o{ attribute_definition_revisions : definition_id
    attribute_definition_revisions o|--o{ attribute_definitions : active_revision_id
    attribute_definition_revisions o|--o{ attribute_definitions : draft_revision_id
    onboarding_trait_offers ||--o{ onboarding_trait_offer_talents : offer_id
    attribute_definition_revisions ||--o{ user_attribute_values : source_revision_id
    attribute_definition_revisions ||--o{ user_attribute_values : definition_revision_id
    attribute_definitions ||--o{ user_attribute_values : attribute_id
    attribute_definition_revisions ||--o{ user_attribute_values : definition_revision_id+attribute_id
    attribute_definition_revisions ||--o{ user_attribute_values : source_revision_id+attribute_id
```

## Catalog and taxonomy

```mermaid
erDiagram
    cultivation_catalog_revisions {
    uuid id PK, UK
    int8 revision UK
    varchar algorithm_version
    bytea catalog_checksum UK
    jsonb root_pool
    jsonb talent_pool
    int8 maximum_offers
    int8 offer_ttl_seconds
    timestamptz created_at
    }
    difficulties {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    varchar name UK
    int8 level UK
    int8 exp_reward
    varchar description
    int8 version
    }
    difficulty_revisions {
    uuid id PK, UK
    timestamptz created_at
    int8 revision
    varchar name
    int8 level
    int8 exp_reward
    varchar description
    bytea checksum
    uuid difficulty_id FK
    }
    element_revisions {
    uuid id PK, UK
    timestamptz created_at
    int8 revision
    varchar name
    varchar code
    varchar description
    bytea checksum
    uuid element_id FK
    }
    elements {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    varchar name UK
    varchar code UK
    varchar description
    int8 version
    }
    levels {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    varchar name UK
    int8 min_exp
    varchar description
    }
    material_categories {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    uuid tenant_id
    varchar name
    varchar description
    }
    material_revision_tags {
    int8 id PK, UK
    uuid tenant_id
    int8 display_order
    uuid revision_id FK
    uuid tag_id FK
    }
    material_revisions {
    uuid id PK, FK, UK
    uuid tenant_id
    int8 revision_number
    varchar title
    varchar description
    varchar content_markdown
    int8 estimated_read_minutes
    timestamptz created_at
    varchar change_summary
    bytea normalized_source_checksum FK
    uuid render_source_id FK, UK
    varchar render_source_kind FK
    uuid render_artifact_id FK, UK
    uuid difficulty_id FK
    uuid material_id FK
    uuid category_id FK
    uuid author_id FK
    }
    material_slugs {
    uuid id PK, UK
    uuid tenant_id
    varchar slug
    varchar state
    timestamptz created_at
    timestamptz retired_at
    uuid material_id FK
    }
    material_tags {
    uuid material_id PK, FK
    uuid tag_id PK, FK
    }
    material_view_dailies {
    uuid id PK, UK
    uuid tenant_id
    date view_day
    bytea viewer_fingerprint
    timestamptz created_at
    timestamptz projected_at
    uuid material_id FK
    }
    materials {
    uuid id PK, FK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    uuid tenant_id
    varchar title
    varchar description
    text content
    int8 group_id
    int8 estimated_read_time
    uuid current_slug_id FK
    varchar current_slug_state FK
    varchar status
    varchar visibility
    uuid current_draft_revision_id FK
    uuid published_revision_id FK
    uuid published_render_source_id FK
    uuid published_render_artifact_id FK
    varchar published_render_source_kind FK
    bytea published_source_checksum FK
    timestamptz published_at
    timestamptz archived_at
    int8 view_count
    int8 version
    uuid difficulty_id FK
    uuid category_id FK
    uuid author_id FK
    }
    ranks {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    varchar name UK
    int8 min_rating
    varchar description
    }
    rarities {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    varchar name UK
    varchar code UK
    int8 weight
    varchar description
    }
    tag_elements {
    uuid tag_id PK, FK
    uuid element_id PK, FK
    }
    tag_revision_elements {
    uuid id PK, UK
    timestamptz created_at
    int8 element_revision FK
    uuid element_id FK
    uuid tag_revision_id FK
    }
    tag_revisions {
    uuid id PK, UK
    timestamptz created_at
    int8 revision
    varchar name
    bytea checksum
    uuid tag_id FK
    }
    tags {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    varchar name UK
    int8 version
    }
    trait_effect_revisions {
    uuid id PK, UK
    int8 revision
    int8 schema_version
    jsonb effect
    jsonb target_element_ids
    bytea checksum UK
    timestamptz effective_at
    timestamptz created_at
    uuid trait_id FK
    }
    traits {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    varchar code UK
    varchar type
    varchar name UK
    varchar description
    int8 display_order
    bool active
    int8 version
    uuid rarity_id FK
    }
    difficulties ||--o{ difficulty_revisions : difficulty_id
    elements ||--o{ element_revisions : element_id
    material_revisions ||--o{ material_revision_tags : revision_id
    tags ||--o{ material_revision_tags : tag_id
    difficulties ||--o{ material_revisions : difficulty_id
    material_categories ||--o{ material_revisions : category_id
    materials ||--o{ material_revisions : material_id
    materials ||--o{ material_slugs : material_id
    materials ||--o{ material_tags : material_id
    tags ||--o{ material_tags : tag_id
    materials ||--o{ material_view_dailies : material_id
    material_revisions o|--o{ materials : current_draft_revision_id+id
    material_slugs o|--o| materials : current_slug_id+id+1 more
    difficulties o|--o{ materials : difficulty_id
    material_categories o|--o{ materials : category_id
    material_revisions o|--o| materials : published_revision_id+id
    material_revisions o|--o{ materials : published_revision_id+published_render_source_id+2 more
    elements ||--o{ tag_elements : element_id
    tags ||--o{ tag_elements : tag_id
    element_revisions ||--o{ tag_revision_elements : element_id+element_revision
    elements ||--o{ tag_revision_elements : element_id
    tag_revisions ||--o{ tag_revision_elements : tag_revision_id
    tags ||--o{ tag_revisions : tag_id
    traits ||--o{ trait_effect_revisions : trait_id
    rarities ||--o{ traits : rarity_id
```

## Problem authoring and test data

```mermaid
erDiagram
    problem_revisions {
    uuid id PK, FK, UK
    uuid tenant_id
    timestamptz created_at
    int8 revision_number
    varchar title
    varchar statement_markdown
    uuid render_source_id FK
    varchar render_source_kind FK
    bytea render_source_checksum FK
    uuid difficulty_id FK
    int8 difficulty_revision FK
    int8 base_exp
    uuid tag_mapping_id FK
    int8 tag_mapping_revision
    jsonb tag_snapshot
    uuid element_mapping_id FK
    int8 element_mapping_revision
    jsonb element_snapshot
    bytea reward_snapshot_checksum
    int8 cpu_time_limit_ms
    int8 wall_time_limit_ms
    int8 memory_limit_kb
    int8 output_limit_bytes
    int8 process_limit
    varchar checker_key
    varchar checker_version
    jsonb checker_config
    jsonb allowed_runtime_keys
    uuid created_by
    bytea content_checksum
    uuid problem_id FK
    uuid testset_revision_id FK
    }
    problem_tags {
    uuid problem_id PK, FK
    uuid tag_id PK, FK
    }
    problems {
    uuid id PK, FK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    uuid tenant_id
    varchar slug
    varchar lifecycle
    int8 version
    uuid tag_mapping_id
    uuid element_mapping_id
    uuid draft_revision_id FK
    uuid draft_render_source_id FK
    varchar draft_render_source_kind FK
    bytea draft_render_source_checksum FK
    uuid draft_render_artifact_id FK
    uuid published_revision_id FK
    uuid published_render_source_id FK
    varchar published_render_source_kind FK
    bytea published_render_source_checksum FK
    uuid published_render_artifact_id FK
    timestamptz published_at
    timestamptz archived_at
    varchar title
    text description
    int8 time_limit_ms
    int8 memory_limit_kb
    bool is_published
    int8 submission_count
    int8 accepted_count
    uuid difficulty_id FK
    uuid author_id FK
    }
    test_assets {
    uuid id PK, UK
    uuid tenant_id
    timestamptz created_at
    bytea sha256
    varchar encoding
    bytea content
    int8 uncompressed_size
    }
    test_cases {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    uuid tenant_id
    uuid problem_id FK
    }
    testcase_groups {
    uuid id PK, UK
    uuid tenant_id
    timestamptz created_at
    int8 group_index
    bool stop_on_failure
    uuid testset_revision_id FK
    }
    testcase_revisions {
    uuid id PK, UK
    uuid tenant_id
    timestamptz created_at
    uuid problem_id FK
    varchar kind
    int8 group_index FK
    int8 order_index
    int8 weight
    bool stop_on_failure FK
    uuid input_asset_id FK
    uuid expected_asset_id FK
    uuid test_case_id FK
    uuid group_id FK
    uuid testset_revision_id FK
    }
    testset_revisions {
    uuid id PK, UK
    uuid tenant_id
    timestamptz created_at
    int8 revision_number
    bytea checksum
    int8 test_count
    int8 total_uncompressed_bytes
    uuid created_by
    uuid problem_id FK
    }
    problems o|--o{ problem_revisions : problem_id+element_mapping_id
    problems ||--o{ problem_revisions : problem_id
    problems ||--o{ problem_revisions : problem_id+tag_mapping_id
    testset_revisions ||--o{ problem_revisions : testset_revision_id+problem_id
    testset_revisions ||--o{ problem_revisions : testset_revision_id
    problems ||--o{ problem_tags : problem_id
    problem_revisions o|--o{ problems : draft_revision_id+id
    problem_revisions o|--o{ problems : draft_revision_id+draft_render_source_id+2 more
    problem_revisions o|--o{ problems : published_revision_id+id
    problem_revisions o|--o{ problems : published_revision_id+published_render_source_id+2 more
    problems ||--o{ test_cases : problem_id
    testset_revisions ||--o{ testcase_groups : testset_revision_id
    testcase_groups ||--o{ testcase_revisions : group_id+testset_revision_id+2 more
    test_assets ||--o{ testcase_revisions : expected_asset_id
    test_assets ||--o{ testcase_revisions : input_asset_id
    test_cases ||--o{ testcase_revisions : test_case_id+problem_id
    test_cases ||--o{ testcase_revisions : test_case_id
    testcase_groups ||--o{ testcase_revisions : group_id
    testset_revisions ||--o{ testcase_revisions : testset_revision_id+problem_id
    testset_revisions ||--o{ testcase_revisions : testset_revision_id
    problems ||--o{ testset_revisions : problem_id
```

## Contests and authored content

```mermaid
erDiagram
    content_render_artifacts {
    uuid id PK, UK
    uuid tenant_id
    varchar render_source_kind FK
    bytea source_checksum FK
    varchar renderer_version
    varchar sanitizer_policy_version
    text sanitized_html
    bytea artifact_checksum
    varchar status
    jsonb diagnostics
    uuid created_by
    timestamptz created_at
    uuid render_source_id FK
    }
    content_render_sources {
    uuid id PK, UK
    uuid tenant_id
    uuid owner_revision_id
    varchar source_kind
    bytea source_checksum
    uuid created_by
    timestamptz created_at
    }
    contest_announcements {
    uuid id PK, FK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    varchar status
    varchar audience
    uuid current_draft_revision_id FK
    varchar current_draft_owner_type FK
    varchar current_draft_content_kind FK
    uuid current_draft_render_source_id FK
    varchar current_draft_render_source_kind FK
    bytea current_draft_normalized_source_checksum FK
    uuid current_draft_render_artifact_id FK
    uuid published_revision_id FK
    varchar published_owner_type FK
    varchar published_content_kind FK
    uuid published_render_source_id FK
    varchar published_render_source_kind FK
    bytea published_normalized_source_checksum FK
    uuid published_render_artifact_id FK
    int8 version
    timestamptz scheduled_for
    timestamptz published_at
    timestamptz withdrawn_at
    uuid contest_id FK
    }
    contest_clarifications {
    uuid id PK, FK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    varchar status
    varchar answer_audience
    uuid question_revision_id FK
    varchar question_owner_type FK
    varchar question_content_kind FK
    uuid question_render_source_id FK
    varchar question_render_source_kind FK
    bytea question_normalized_source_checksum FK
    uuid question_render_artifact_id FK
    uuid current_public_question_revision_id FK
    varchar current_public_question_owner_type FK
    varchar current_public_question_content_kind FK
    uuid current_public_question_render_source_id FK
    varchar current_public_question_render_source_kind FK
    bytea current_public_question_normalized_source_checksum FK
    uuid current_public_question_render_artifact_id FK
    uuid current_answer_revision_id FK
    varchar current_answer_owner_type FK
    varchar current_answer_content_kind FK
    uuid current_answer_render_source_id FK
    varchar current_answer_render_source_kind FK
    bytea current_answer_normalized_source_checksum FK
    uuid current_answer_render_artifact_id FK
    int8 version
    timestamptz answered_at
    timestamptz closed_at
    timestamptz withdrawn_at
    uuid contest_id FK
    uuid contest_problem_id FK
    uuid requester_id FK
    }
    contest_content_commands {
    uuid id PK, UK
    uuid tenant_id
    varchar command_kind
    uuid idempotency_key
    bytea request_hash
    uuid actor_session_id
    varchar result_owner_type
    uuid result_content_id
    uuid result_revision_id
    int8 result_version
    bytea result_projection
    timestamptz created_at
    uuid contest_id FK
    uuid actor_user_id FK
    }
    contest_content_revisions {
    uuid id PK, FK, UK
    uuid tenant_id
    varchar owner_type
    uuid owner_id
    varchar content_kind
    int8 revision_number
    varchar title
    text markdown
    uuid render_source_id FK
    varchar render_source_kind FK
    bytea normalized_source_checksum FK
    uuid render_artifact_id FK
    timestamptz created_at
    uuid author_id FK
    }
    contest_draft_problems {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    int8 display_order
    varchar alias
    int8 points
    bool visible_before_start
    uuid contest_id FK
    uuid problem_id FK
    }
    contest_problem_results {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    bool accepted
    int8 accepted_elapsed_ms
    int8 wrong_attempts_before_accept
    int8 best_score
    int8 last_accepted_sequence
    int8 version
    uuid contest_id FK
    uuid contest_problem_id FK
    uuid problem_id FK
    uuid last_scoring_submission_id FK
    uuid user_id FK
    }
    contest_problems {
    uuid id PK, UK
    uuid tenant_id
    timestamptz created_at
    int8 display_order
    varchar alias
    int8 points
    jsonb penalty_policy
    bool visible_before_start
    varchar checker_key
    varchar checker_version
    jsonb checker_config
    jsonb allowed_runtime_keys
    bytea snapshot_checksum
    uuid contest_id FK
    uuid problem_id FK
    uuid problem_revision_id FK
    uuid testset_revision_id FK
    }
    contest_registration_transitions {
    uuid id PK, UK
    uuid tenant_id
    timestamptz created_at
    uuid contest_id FK
    uuid user_id FK
    uuid command_id
    bytea command_hash
    int8 registration_version
    int8 official_submission_count
    varchar mutation
    varchar from_status
    varchar to_status
    varchar source
    uuid actor_user_id
    uuid actor_session_id
    varchar reason
    timestamptz occurred_at
    uuid registration_id FK
    }
    contest_registrations {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    varchar status
    varchar source
    int8 version
    int8 official_submission_count
    timestamptz registered_at
    timestamptz withdrawn_at
    timestamptz banned_at
    varchar reason
    uuid contest_id FK
    uuid user_id FK
    }
    contest_scoring_attempts {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    timestamptz submitted_at
    int8 submission_elapsed_ms
    int8 contest_submission_sequence
    int8 active_generation
    varchar terminal_verdict
    int8 judgement_version
    uuid source_event_id UK
    int8 version
    uuid contest_id FK
    uuid contest_problem_id FK
    uuid problem_id FK
    uuid submission_id FK, UK
    uuid user_id FK
    }
    contest_standings {
    uuid id PK, UK
    uuid tenant_id
    int8 solved_count
    int8 penalty
    jsonb problem_results
    int8 last_accepted_elapsed_ms
    int8 version
    int8 frozen_solved_count
    int8 frozen_penalty
    jsonb frozen_problem_results
    jsonb frozen_pending_problem_attempts
    int8 frozen_pending_attempts
    int8 frozen_last_accepted_elapsed_ms
    int8 frozen_version
    uuid contest_id FK
    uuid user_id FK
    }
    contest_transitions {
    uuid id PK, UK
    uuid tenant_id
    timestamptz created_at
    uuid command_id
    bytea command_hash
    int8 version
    varchar from_state
    varchar to_state
    uuid actor_user_id
    uuid actor_session_id
    varchar reason
    timestamptz occurred_at
    uuid contest_id FK
    }
    contests {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    uuid tenant_id
    varchar title
    text description
    timestamptz start_time
    timestamptz end_time
    varchar status
    int8 version
    varchar registration_mode
    timestamptz registration_opens_at
    timestamptz registration_closes_at
    int8 max_participants
    int8 next_submission_sequence
    varchar scoring_policy
    int8 scoring_policy_version
    int8 standings_projection_version
    timestamptz freeze_standings_at
    bool rated
    varchar rating_algorithm_version
    timestamptz published_at
    timestamptz started_at
    timestamptz ended_at
    timestamptz cancelled_at
    timestamptz rating_completed_at
    uuid author_id FK
    }
    content_render_sources ||--o{ content_render_artifacts : render_source_id
    content_render_sources ||--o{ content_render_artifacts : render_source_id+render_source_kind+1 more
    contests ||--o{ contest_announcements : contest_id
    content_render_artifacts ||--o{ contest_announcements : current_draft_render_artifact_id+current_draft_render_source_id+2 more
    contest_content_revisions ||--o| contest_announcements : current_draft_revision_id+current_draft_owner_type+5 more
    content_render_artifacts o|--o{ contest_announcements : published_render_artifact_id+published_render_source_id+2 more
    contest_content_revisions o|--o| contest_announcements : published_revision_id+published_owner_type+5 more
    content_render_artifacts o|--o{ contest_clarifications : current_answer_render_artifact_id+current_answer_render_source_id+2 more
    contest_content_revisions o|--o| contest_clarifications : current_answer_revision_id+current_answer_owner_type+5 more
    contest_problems o|--o{ contest_clarifications : contest_problem_id+contest_id
    contest_problems o|--o{ contest_clarifications : contest_problem_id
    contests ||--o{ contest_clarifications : contest_id
    content_render_artifacts o|--o{ contest_clarifications : current_public_question_render_artifact_id+current_public_question_render_source_id+2 more
    contest_content_revisions o|--o| contest_clarifications : current_public_question_revision_id+current_public_question_owner_type+5 more
    content_render_artifacts ||--o{ contest_clarifications : question_render_artifact_id+question_render_source_id+2 more
    contest_content_revisions ||--o| contest_clarifications : question_revision_id+question_owner_type+5 more
    contests ||--o{ contest_content_commands : contest_id
    content_render_artifacts ||--o| contest_content_revisions : render_artifact_id+render_source_id+2 more
    content_render_sources ||--o| contest_content_revisions : render_source_id+id+2 more
    contests ||--o{ contest_draft_problems : contest_id
    contest_problems ||--o{ contest_problem_results : contest_problem_id
    contests ||--o{ contest_problem_results : contest_id
    contests ||--o{ contest_problems : contest_id
    contest_registrations ||--o{ contest_registration_transitions : registration_id
    contest_registrations ||--o{ contest_registration_transitions : registration_id+contest_id+1 more
    contests ||--o{ contest_registrations : contest_id
    contest_problems ||--o{ contest_scoring_attempts : contest_problem_id
    contests ||--o{ contest_scoring_attempts : contest_id
    contests ||--o{ contest_standings : contest_id
    contests ||--o{ contest_transitions : contest_id
```

## Submissions and judging

```mermaid
erDiagram
    activated_judge_capabilities {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar release_id
    varchar approved_release_manifest_checksum
    uuid actor_id
    uuid audit_id
    varchar reason
    varchar judge_spec_protocol FK
    varchar runtime_key FK
    varchar runtime_profile_version FK
    varchar compiler_version FK
    varchar runtime_bootstrap_version FK
    varchar compile_command_id FK
    varchar run_command_id FK
    varchar image_digest FK
    varchar manifest_version FK
    varchar manifest_checksum FK
    varchar supervisor_protocol FK
    varchar checker_key FK
    varchar checker_version FK
    varchar capability_profile_hash FK
    varchar checker_implementation_checksum FK
    varchar smoke_checksum FK
    varchar golden_checksum FK
    uuid proof_worker_instance_id FK
    uuid proof_boot_id FK
    varchar state
    timestamptz activated_at
    timestamptz retired_at
    uuid retired_by
    uuid retirement_audit_id
    varchar retirement_reason
    uuid proof_evidence_id FK
    }
    checker_profiles {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar checker_key
    varchar checker_version
    varchar implementation_checksum
    varchar config_kind
    bool active
    }
    judge_attempts {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    uuid job_id FK
    uuid submission_id FK
    int8 generation FK
    uuid judge_spec_id FK
    int8 attempt_number
    varchar lease_owner
    bytea lease_token_hash UK
    uuid worker_id FK
    uuid worker_boot_id FK
    varchar origin_cid
    varchar state
    varchar failure_classification
    varchar failure_code
    varchar failure_summary
    timestamptz started_at
    timestamptz heartbeat_at
    timestamptz lease_until
    timestamptz retry_at
    timestamptz finished_at
    varchar runtime_profile_version FK
    varchar compiler_version FK
    varchar runtime_bootstrap_version FK
    varchar supervisor_protocol_version FK
    varchar sandbox_image_digest FK
    varchar artifact_manifest_checksum FK
    }
    mq_inbox {
    int8 id PK, UK
    varchar consumer
    varchar message_id
    timestamptz created_at
    }
    judge_specs {
    uuid id PK, UK
    uuid tenant_id
    timestamptz created_at
    uuid submission_id FK
    uuid job_id FK, UK
    varchar lane
    int8 base_priority
    int8 max_attempts
    varchar origin_cid
    varchar origin_traceparent
    uuid user_id FK
    uuid problem_id FK
    int8 generation
    uuid problem_revision_id FK
    uuid testset_revision_id FK
    varchar language
    varchar runtime_key
    varchar runtime_profile_version
    varchar compiler_version
    varchar runtime_bootstrap_version
    varchar sandbox_image_digest
    varchar compile_command_id
    varchar run_command_id
    varchar artifact_manifest_version
    varchar artifact_manifest_checksum
    jsonb artifact_manifest
    varchar supervisor_protocol_version
    varchar checker_key
    varchar checker_version
    jsonb checker_config
    varchar release_id
    varchar approved_release_manifest_checksum
    varchar checker_implementation_checksum
    varchar capability_profile_hash
    jsonb reward_snapshot
    bytea reward_snapshot_checksum
    int8 cpu_time_limit_ms
    int8 wall_time_limit_ms
    int8 memory_limit_kb
    int8 output_limit_bytes
    int8 process_limit
    int8 compile_cpu_time_limit_ms
    int8 compile_wall_time_limit_ms
    int8 total_attempt_wall_time_limit_ms
    bytea source_sha256
    varchar judge_spec_protocol
    bytea spec_checksum
    }
    judge_test_results {
    uuid id PK, UK
    uuid tenant_id
    timestamptz created_at
    uuid attempt_id FK
    uuid judge_spec_id FK
    uuid testset_revision_id FK
    uuid group_id FK
    int8 group_index FK
    bool group_stop_on_failure FK
    uuid testcase_revision_id FK
    int8 case_order FK
    int8 execution_order
    varchar test_kind FK
    varchar verdict
    int8 time_ms
    int8 memory_kb
    int8 exit_code
    int8 terminating_signal
    int8 stdout_bytes
    int8 stderr_bytes
    varchar safe_diagnostic
    jsonb checker_metadata
    timestamptz execution_started_at
    timestamptz execution_completed_at
    }
    judge_worker_capabilities {
    uuid id PK, UK
    uuid boot_id FK
    varchar judge_spec_protocol
    varchar runtime_key
    varchar runtime_profile_version
    varchar compiler_version
    varchar runtime_bootstrap_version
    varchar compile_command_id
    varchar run_command_id
    varchar image_digest
    varchar manifest_version
    varchar manifest_checksum
    varchar supervisor_protocol
    varchar checker_key
    varchar checker_version
    varchar capability_profile_hash
    varchar smoke_checksum
    varchar checker_implementation_checksum
    varchar golden_checksum
    timestamptz probed_at
    bool passing
    timestamptz created_at
    uuid worker_instance_id FK
    }
    judge_worker_instances {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar worker_key
    uuid boot_id UK
    timestamptz boot_started_at
    timestamptz heartbeat_at
    bool claims_enabled
    int8 total_capacity
    int8 free_capacity
    }
    runtime_profiles {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar runtime_key
    varchar language
    varchar display_name
    varchar profile_version
    varchar compiler_version
    varchar runtime_bootstrap_version
    varchar sandbox_image_digest
    varchar compile_command_id
    varchar run_command_id
    int default_compile_timeout_ms
    varchar manifest_version
    varchar manifest_checksum
    jsonb artifact_manifest
    bool active
    }
    submission_judgements {
    uuid id PK, UK
    uuid tenant_id
    timestamptz created_at
    uuid submission_id FK
    int8 generation FK
    uuid judge_spec_id FK, UK
    uuid problem_revision_id FK
    uuid testset_revision_id FK
    varchar verdict
    int8 passed_count
    int8 total_count
    int8 maximum_time_ms
    int8 maximum_memory_kb
    varchar compile_diagnostic_summary
    bytea judge_spec_checksum FK
    jsonb reward_snapshot
    bytea reward_snapshot_checksum FK
    varchar runtime_profile_version FK
    varchar compiler_version FK
    varchar runtime_bootstrap_version FK
    varchar supervisor_protocol_version FK
    varchar sandbox_image_digest FK
    varchar artifact_manifest_checksum FK
    varchar release_id FK
    varchar approved_release_manifest_checksum FK
    varchar checker_implementation_checksum FK
    uuid winning_attempt_id FK, UK
    timestamptz completed_at
    varchar origin_cid
    }
    submissions {
    uuid id PK, FK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    uuid tenant_id
    uuid contest_problem_id FK
    int8 contest_scoring_policy_version
    timestamptz submitted_at
    int8 contest_elapsed_ms
    int8 contest_submission_sequence
    varchar language
    varchar runtime_key
    text source_code
    bytea source_sha256
    int8 version
    int8 latest_generation
    varchar latest_generation_phase
    varchar latest_generation_outcome
    uuid active_judgement_id FK
    int8 active_judgement_generation FK
    varchar active_verdict FK
    varchar idempotency_key
    bytea request_hash
    varchar origin_cid
    timestamptz latest_generation_queued_at
    timestamptz latest_generation_started_at
    timestamptz latest_generation_completed_at
    varchar status
    timestamptz judged_at
    int8 verdict_version
    int8 passed_count
    int8 total_count
    int8 time_ms
    int8 memory_kb
    text error_message
    uuid contest_id FK
    uuid problem_id FK
    uuid user_id FK
    }
    judge_worker_capabilities ||--o{ activated_judge_capabilities : proof_evidence_id+proof_worker_instance_id+18 more
    judge_specs ||--o{ judge_attempts : judge_spec_id+runtime_profile_version+5 more
    judge_specs ||--o{ judge_attempts : job_id+submission_id+generation+judge_spec_id
    judge_worker_instances ||--o{ judge_attempts : worker_id+worker_boot_id
    submissions ||--o{ judge_specs : submission_id+user_id+1 more
    judge_attempts ||--o{ judge_test_results : attempt_id+judge_spec_id
    judge_specs ||--o{ judge_test_results : judge_spec_id+testset_revision_id
    judge_worker_instances ||--o{ judge_worker_capabilities : worker_instance_id+boot_id
    judge_specs ||--o{ submission_judgements : judge_spec_id+submission_id+14 more
    judge_attempts o|--o{ submission_judgements : winning_attempt_id+submission_id+2 more
    submission_judgements o|--o{ submissions : active_judgement_id+id+2 more
```

## Ratings, progression, and rewards

```mermaid
erDiagram
    contest_rating_results {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    int8 prior_rating
    int8 prior_rated_contest_count
    int8 rank_position
    float8 actual_rank
    float8 expected_rank
    int8 delta
    int8 new_rating
    uuid rating_run_id FK
    uuid user_id FK
    }
    contest_rating_runs {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    int8 rating_sequence
    int8 run_version
    int8 standings_projection_version
    varchar algorithm_version
    varchar status
    varchar skip_code
    uuid actor_id
    varchar reason
    bytea input_checksum
    int8 participant_count
    varchar failure_code
    timestamptz applied_at
    uuid contest_id FK
    uuid rating_sequence_slot_id FK
    }
    contest_user_ratings {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    int8 rating
    int8 rated_contest_count
    int8 applied_sequence
    int8 revision
    uuid projection_generation_id FK
    uuid user_id FK
    }
    cultivation_ranking_privacy_changes {
    uuid id PK, UK
    uuid tenant_id
    uuid user_id
    varchar from_visibility
    varchar to_visibility
    int8 from_version
    int8 to_version
    int8 projection_revision
    bytea request_checksum
    varchar reason
    varchar correlation_id
    timestamptz occurred_at
    timestamptz created_at
    }
    cultivation_ranking_projections {
    uuid id PK, UK
    uuid tenant_id
    uuid public_id UK
    varchar visibility
    int8 privacy_version
    int8 projection_revision
    int8 progression_source_version
    int8 rating_source_version
    int8 total_exp
    int8 rating
    timestamptz progression_updated_at
    timestamptz rating_updated_at
    timestamptz created_at
    timestamptz updated_at
    uuid user_id FK
    }
    cultivation_ranking_states {
    uuid id PK, UK
    uuid tenant_id
    varchar key
    int8 revision
    timestamptz last_reconciled_at
    timestamptz created_at
    timestamptz updated_at
    }
    progression_ledger_entries {
    uuid id PK, UK
    uuid tenant_id
    uuid user_id
    varchar kind
    varchar source_type
    uuid source_aggregate_id
    int8 source_aggregate_version
    uuid source_transition_id UK
    uuid source_event_id UK
    int8 total_exp_delta
    int8 balance_before
    int8 balance_after
    int8 progression_version
    jsonb element_deltas
    jsonb difficulty_deltas
    jsonb tag_deltas
    bytea source_checksum
    jsonb provenance
    varchar correlation_id
    timestamptz occurred_at
    timestamptz created_at
    uuid reversed_entry_id FK, UK
    uuid reward_rule_revision_id FK
    uuid reward_profile_revision_id FK
    }
    rating_histories {
    uuid id PK, UK
    uuid tenant_id
    int8 rating_sequence
    int8 run_version
    int8 old_rating
    int8 new_rating
    int8 rank_position
    int8 prior_rated_contest_count
    float8 actual_rank
    float8 expected_rank
    int8 delta
    varchar algorithm_version
    uuid contest_id FK
    uuid rating_run_id FK
    uuid user_id FK
    }
    rating_projection_generations {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    varchar status
    int8 based_on_projection_revision
    int8 through_sequence
    bytea checksum
    timestamptz verified_at
    timestamptz activated_at
    }
    rating_run_chain_entries {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    int8 rating_sequence
    uuid rating_run_id FK
    uuid chain_id FK
    }
    rating_run_chains {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    varchar status
    uuid based_on_chain_id
    int8 through_sequence
    bytea checksum
    timestamptz verified_at
    timestamptz activated_at
    }
    rating_sequence_slots {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    int8 rating_sequence
    timestamptz effective_end_at
    timestamptz assigned_at
    uuid contest_id FK
    }
    rating_states {
    varchar id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    int8 next_sequence
    int8 applied_sequence
    int8 projection_revision
    uuid active_projection_generation_id FK
    uuid active_run_chain_id FK
    }
    reward_rule_revisions {
    uuid id PK, UK
    uuid tenant_id
    varchar rule_key
    int8 revision
    varchar algorithm_version
    jsonb configuration
    bytea checksum
    bytea request_checksum
    timestamptz effective_from
    timestamptz created_at
    }
    solve_reward_cursors {
    uuid id PK, UK
    uuid tenant_id
    uuid solve_id UK
    uuid user_id
    uuid problem_id
    int8 last_applied_version
    varchar current_status
    uuid active_ledger_entry_id
    uuid last_transition_id
    uuid last_event_id
    bytea last_transition_hash
    varchar reconciliation_state
    int8 missing_from_version
    int8 missing_to_version
    timestamptz created_at
    timestamptz updated_at
    }
    solve_reward_processed_transitions {
    uuid id PK, UK
    uuid tenant_id
    uuid solve_id
    uuid user_id
    uuid problem_id
    int8 aggregate_version
    uuid transition_id UK
    uuid event_id UK
    bytea transition_hash
    varchar outcome
    uuid ledger_entry_id
    varchar correlation_id
    timestamptz occurred_at
    timestamptz processed_at
    }
    user_difficulty_stats {
    uuid id PK, UK
    uuid tenant_id
    int8 solved_count
    uuid difficulty_id FK
    uuid user_id FK
    }
    user_element_exps {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    uuid tenant_id
    int8 exp
    uuid element_id FK
    uuid user_id FK
    }
    user_problem_solve_transitions {
    uuid id PK, UK
    uuid tenant_id
    timestamptz created_at
    uuid event_id UK
    uuid solve_id FK
    uuid user_id FK
    uuid problem_id FK
    int8 from_version
    int8 to_version
    varchar from_status
    varchar to_status
    uuid from_submission_id FK
    uuid to_submission_id FK
    uuid from_judgement_id FK
    uuid to_judgement_id FK
    int8 from_generation FK
    int8 to_generation FK
    uuid from_problem_revision_id FK
    uuid to_problem_revision_id FK
    jsonb from_reward_facts
    jsonb to_reward_facts
    bytea from_reward_facts_checksum FK
    bytea to_reward_facts_checksum FK
    uuid from_reward_grant_source_id FK
    uuid to_reward_grant_source_id FK
    varchar from_reward_provenance
    varchar to_reward_provenance
    timestamptz from_solved_at
    timestamptz to_solved_at
    varchar provenance
    timestamptz occurred_at
    varchar correlation_id
    }
    user_problem_solves {
    uuid id PK, FK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    uuid user_id FK
    uuid problem_id FK
    varchar status
    uuid active_submission_id FK
    uuid active_judgement_id FK
    int8 active_generation FK
    uuid active_problem_revision_id FK
    jsonb reward_facts
    bytea reward_facts_checksum FK
    uuid active_reward_transition_id FK, UK
    varchar reward_provenance
    timestamptz solved_at
    int8 version FK
    }
    user_reward_profile_revisions {
    uuid id PK, UK
    uuid tenant_id
    int8 revision
    bytea assignment_checksum
    varchar source
    uuid command_id
    bytea request_checksum
    timestamptz effective_at
    timestamptz created_at
    uuid source_offer_id FK, UK
    uuid user_id FK
    }
    user_reward_profile_traits {
    uuid id PK, UK
    uuid tenant_id
    varchar trait_code
    varchar trait_type
    varchar trait_name
    varchar trait_description
    varchar rarity_code
    varchar rarity_name
    varchar slot
    int8 slot_order
    timestamptz created_at
    uuid trait_id FK
    uuid trait_effect_revision_id FK
    uuid profile_revision_id FK
    }
    user_solved_problems {
    uuid id PK, UK
    uuid tenant_id
    timestamptz solved_at
    uuid problem_id FK
    uuid user_id FK
    }
    user_stats {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    uuid tenant_id
    int8 total_exp
    int8 rating
    int8 total_submissions
    int8 accepted_count
    int8 progression_version
    int8 rating_version
    timestamptz progression_updated_at
    timestamptz rating_updated_at
    uuid user_id FK
    }
    user_tag_stats {
    uuid id PK, UK
    uuid tenant_id
    int8 solved_count
    uuid tag_id FK
    uuid user_id FK
    }
    user_traits {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    timestamptz deleted_at
    varchar deleted_by
    uuid tenant_id
    uuid trait_id FK
    uuid user_id FK
    }
    contest_rating_runs ||--o{ contest_rating_results : rating_run_id
    rating_sequence_slots ||--o{ contest_rating_runs : rating_sequence_slot_id
    rating_projection_generations ||--o{ contest_user_ratings : projection_generation_id
    progression_ledger_entries o|--o| progression_ledger_entries : reversed_entry_id
    reward_rule_revisions o|--o{ progression_ledger_entries : reward_rule_revision_id
    user_reward_profile_revisions o|--o{ progression_ledger_entries : reward_profile_revision_id
    contest_rating_runs o|--o{ rating_histories : rating_run_id
    contest_rating_runs ||--o{ rating_run_chain_entries : rating_run_id
    rating_run_chains ||--o{ rating_run_chain_entries : chain_id
    rating_projection_generations ||--o{ rating_states : active_projection_generation_id
    rating_run_chains ||--o{ rating_states : active_run_chain_id
    user_problem_solve_transitions o|--o{ user_problem_solve_transitions : from_reward_grant_source_id+solve_id
    user_problem_solve_transitions o|--o{ user_problem_solve_transitions : to_reward_grant_source_id+solve_id
    user_problem_solves ||--o{ user_problem_solve_transitions : solve_id+user_id+1 more
    user_problem_solve_transitions o|--o{ user_problem_solves : active_reward_transition_id+id+1 more
    user_reward_profile_revisions ||--o{ user_reward_profile_traits : profile_revision_id
```

## Notifications and delivery

```mermaid
erDiagram
    notification_campaign_confirmations {
    uuid id PK, UK
    uuid tenant_id
    bytea nonce_hash UK
    uuid actor_id
    uuid session_id
    uuid campaign_revision_id
    uuid render_source_id
    varchar render_source_kind
    bytea normalized_source_checksum
    uuid render_artifact_id
    bytea audience_fingerprint
    int8 expected_campaign_version
    timestamptz scheduled_for
    timestamptz dry_run_estimated_at
    int8 dry_run_recipient_count
    timestamptz issued_at
    timestamptz expires_at
    timestamptz consumed_at
    uuid consumed_by_idempotency_key
    bytea schedule_request_hash
    uuid operation_id UK
    uuid campaign_id FK
    }
    notification_campaign_explicit_users {
    uuid id PK, UK
    uuid tenant_id
    timestamptz created_at
    uuid campaign_revision_id FK
    uuid user_id FK
    }
    notification_campaign_recipients {
    uuid id PK, UK
    uuid tenant_id
    uuid source_event_id UK
    varchar status
    varchar skip_code
    varchar failure_code
    int8 attempt_count
    timestamptz next_attempt_at
    timestamptz created_at
    timestamptz last_attempt_at
    timestamptz processed_at
    uuid notification_id FK, UK
    uuid campaign_id FK
    uuid campaign_revision_id FK
    uuid user_id FK
    }
    notification_campaign_revisions {
    uuid id PK, UK
    uuid tenant_id
    int8 revision_number
    varchar title
    text body_markdown
    uuid body_render_source_id
    varchar body_render_source_kind
    uuid body_render_artifact_id
    varchar action_path
    varchar audience_kind
    uuid audience_role_id
    bytea normalized_source_checksum
    timestamptz created_at
    uuid campaign_id FK
    uuid author_id FK
    }
    notification_campaigns {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    varchar status
    uuid current_draft_revision_id
    uuid scheduled_revision_id
    uuid scheduled_render_source_id
    varchar scheduled_render_source_kind
    bytea scheduled_normalized_source_checksum
    uuid scheduled_render_artifact_id
    uuid operation_id UK
    int8 version
    timestamptz scheduled_for
    varchar last_failure_code
    uuid scheduled_by
    uuid cancelled_by
    varchar schedule_reason
    varchar cancel_reason
    timestamptz scheduled_at
    timestamptz started_at
    timestamptz completed_at
    timestamptz cancelled_at
    uuid created_by FK
    }
    notification_inbox_states {
    uuid user_id PK, UK
    uuid tenant_id
    int8 version
    int8 unread_count
    timestamptz updated_at
    }
    notification_preferences {
    uuid id PK, UK
    uuid tenant_id
    varchar category
    bool in_app
    int8 version
    timestamptz updated_at
    uuid user_id FK
    }
    notifications {
    uuid id PK, UK
    uuid tenant_id
    varchar type
    varchar category
    varchar content_kind
    varchar title_key
    varchar body_key
    jsonb params
    varchar action_path
    uuid source_event_id
    int8 version
    timestamptz created_at
    timestamptz read_at
    timestamptz archived_at
    timestamptz expires_at
    uuid campaign_revision_id FK
    uuid user_id FK
    }
    security_email_deliveries {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar kind
    varchar provider_idempotency_key UK
    bytea payload_ciphertext
    varchar key_id
    timestamptz payload_expires_at
    varchar status
    int8 attempt_count
    timestamptz next_attempt_at
    varchar lease_owner
    uuid lease_token
    timestamptz leased_until
    timestamptz sent_at
    timestamptz dead_at
    timestamptz cancelled_at
    varchar last_error_class
    timestamptz ciphertext_erased_at
    uuid password_reset_token_id FK
    uuid verification_token_id FK
    }
    notification_campaigns ||--o{ notification_campaign_confirmations : campaign_id
    notification_campaign_revisions ||--o{ notification_campaign_explicit_users : campaign_revision_id
    notification_campaign_revisions ||--o{ notification_campaign_recipients : campaign_revision_id
    notification_campaigns ||--o{ notification_campaign_recipients : campaign_id
    notifications o|--o| notification_campaign_recipients : notification_id
    notification_campaigns ||--o{ notification_campaign_revisions : campaign_id
    notification_campaign_revisions o|--o{ notifications : campaign_revision_id
```

## Platform, i18n, operations, and realtime

```mermaid
erDiagram
    audit_logs {
    uuid id PK, UK
    uuid actor_user_id
    uuid actor_session_id
    varchar action
    varchar resource
    varchar resource_id
    varchar reason
    jsonb before_data
    jsonb after_data
    varchar correlation_id
    timestamptz occurred_at
    timestamptz created_at
    uuid tenant_id FK
    }
    i18n_translations {
    int8 id PK, UK
    varchar domain
    varchar key
    varchar locale
    varchar form
    text value
    timestamptz created_at
    timestamptz updated_at
    }
    operation_batches {
    uuid id PK, UK
    uuid tenant_id
    int8 sequence
    uuid lease_token
    jsonb input_checkpoint
    jsonb output_checkpoint
    int8 processed_count
    int8 succeeded_count
    int8 failed_count
    jsonb failure_summary
    timestamptz started_at
    timestamptz completed_at
    timestamptz created_at
    uuid operation_id FK
    }
    command_receipts {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    varchar receipt_type
    varchar scope_type
    varchar scope_id
    uuid tenant_id
    uuid idempotency_key
    bytea request_fingerprint
    varchar fingerprint_key_id
    jsonb result_payload
    jsonb result_metadata
    bytea response_ciphertext
    varchar encryption_key_id
    timestamptz expires_at
    timestamptz recovered_at
    timestamptz erased_at
    uuid audit_id UK
    }
    operations {
    uuid id PK, UK
    timestamptz created_at
    timestamptz updated_at
    uuid tenant_id
    varchar kind
    uuid idempotency_key
    bytea request_hash
    jsonb request_payload
    uuid actor_user_id
    uuid actor_session_id
    uuid audit_id UK
    varchar reason
    varchar correlation_id
    varchar status
    varchar requested_action
    int8 total_count
    int8 processed_count
    int8 succeeded_count
    int8 failed_count
    int8 next_batch_sequence
    int8 batch_size
    jsonb checkpoint
    int8 version
    varchar lease_owner
    uuid lease_token
    timestamptz leased_until
    timestamptz not_before
    timestamptz available_at
    int8 attempt_count
    varchar last_error_code
    timestamptz started_at
    timestamptz finished_at
    }
    outbox_events {
    uuid id PK, UK
    varchar event_type
    varchar aggregate_type
    uuid aggregate_id
    int8 aggregate_version
    varchar correlation_id
    varchar traceparent
    uuid causation_id
    jsonb payload
    timestamptz occurred_at
    timestamptz created_at
    varchar state
    int8 attempt_count
    varchar lease_owner
    varchar lease_token
    timestamptz leased_until
    timestamptz next_attempt_at
    timestamptz last_attempt_at
    timestamptz published_at
    timestamptz dead_at
    varchar publish_reference
    varchar last_error_code
    bool ambiguous
    uuid tenant_id FK
    }
    realtime_cursor_states {
    varchar id PK, UK
    int8 last_sequence
    timestamptz updated_at
    }
    realtime_events {
    uuid id PK, UK
    varchar event_id
    varchar topic
    int8 sequence UK
    varchar type
    int8 aggregate_version
    timestamptz occurred_at
    jsonb data
    varchar delivery_class
    varchar coalesce_key
    bytea evidence_hash
    timestamptz created_at
    }
    operations ||--o{ operation_batches : operation_id
```
