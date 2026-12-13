package configuration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/viper"

	gcsettings "github.com/huynhanx03/go-common/pkg/settings"
)

const (
	defaultEnvironment = "local"
	configEnvironment  = "GO_ENV"
	maximumSecretBytes = 64 << 10
)

// Generic config blocks are shared via go-common; aliases keep existing
// references (settings.Server, settings.JWT, ...) working unchanged.
type (
	Env                  = gcsettings.Env
	Server               = gcsettings.Server
	RateLimitConfig      = gcsettings.RateLimitConfig
	CircuitBreakerConfig = gcsettings.CircuitBreakerConfig
	Logger               = gcsettings.Logger
	Database             = gcsettings.Database
	JWT                  = gcsettings.JWT
	Snowflake            = gcsettings.Snowflake
	SnowflakeNode        = gcsettings.SnowflakeNode
	Temporal             = gcsettings.Temporal
	TemporalWorker       = gcsettings.TemporalWorker
)

const (
	EnvDev     = gcsettings.EnvDev
	EnvStaging = gcsettings.EnvStaging
	EnvProd    = gcsettings.EnvProd
)

// Config is the application configuration for the Judgify API,
// composing shared blocks from go-common with Judgify-specific sections.
type Config struct {
	Server         Server         `mapstructure:"server"`
	Logger         Logger         `mapstructure:"logger"`
	Database       Database       `mapstructure:"database"`
	ObjectStorage  ObjectStorage  `mapstructure:"object_storage"`
	Migration      Migration      `mapstructure:"migration"`
	Observability  Observability  `mapstructure:"observability"`
	SnowflakeNode  SnowflakeNode  `mapstructure:"snowflake_node"`
	JWT            JWT            `mapstructure:"jwt"`
	Authentication Authentication `mapstructure:"authentication"`
	Google         Google         `mapstructure:"google"`
	GitHub         GitHub         `mapstructure:"github"`
	Resend         Resend         `mapstructure:"resend"`
	SecurityEmail  SecurityEmail  `mapstructure:"security_email"`
	FCM            FCM            `mapstructure:"fcm"`
	Judge          Judge          `mapstructure:"judge"`
	NATS           NATS           `mapstructure:"nats"`
	Outbox         Outbox         `mapstructure:"outbox"`
	Temporal       Temporal       `mapstructure:"temporal"`
	TemporalWorker TemporalWorker `mapstructure:"temporal_worker"`
	Operation      Operation      `mapstructure:"operation"`
	AdminCommand   AdminCommand   `mapstructure:"admin_command"`
}

// Migration bounds the finite operator-only schema migration command. Zero
// values use production-safe defaults in the migration runner.
type Migration struct {
	ApplyTimeoutSeconds   int `mapstructure:"apply_timeout_seconds"`
	LockTimeoutSeconds    int `mapstructure:"lock_timeout_seconds"`
	ConnectTimeoutSeconds int `mapstructure:"connect_timeout_seconds"`
}

// ObjectStorage contains the S3-compatible connection used for immutable
// judge packages. The bucket is provisioned by infrastructure, not by API
// startup.
type ObjectStorage struct {
	Endpoint          string `mapstructure:"endpoint"`
	Bucket            string `mapstructure:"bucket"`
	Region            string `mapstructure:"region"`
	AccessKey         string `mapstructure:"access_key"`
	SecretKey         string `mapstructure:"secret_key"`
	Secure            bool   `mapstructure:"secure"`
	CacheDirectory    string `mapstructure:"cache_directory"`
	CacheMaximumBytes int64  `mapstructure:"cache_maximum_bytes"`
}

// Observability defines immutable build identity plus one private probe
// listener per long-running role. These listeners are for the container
// network and host operator only; the public reverse proxy must never route
// their /metrics endpoint.
type Observability struct {
	Version                      string        `mapstructure:"version"`
	TraceEndpoint                string        `mapstructure:"trace_endpoint"`
	APIProbeAddress              string        `mapstructure:"api_probe_address"`
	WorkerProbeAddress           string        `mapstructure:"worker_probe_address"`
	EnvoyAuthzAddress            string        `mapstructure:"envoy_authz_address"`
	EnvoyAuthzCertificatePath    string        `mapstructure:"envoy_authz_certificate_path"`
	EnvoyAuthzPrivateKeyPath     string        `mapstructure:"envoy_authz_private_key_path"`
	EnvoyAuthzClientCAPath       string        `mapstructure:"envoy_authz_client_ca_path"`
	DebugMaximumDuration         time.Duration `mapstructure:"debug_maximum_duration"`
	DebugRecentAuthenticationTTL time.Duration `mapstructure:"debug_recent_authentication_ttl"`
}

// Authentication contains Judgify's application-level session and token
// policy. Cryptographic material stays in JWT.Secret so deployments have one
// secret source; distinct HMAC and AEAD keys are derived with domain-separated
// labels by the identity package. PreviousSecretKeyIDs retains derived keys
// during a key-ID rotation; SecretKeyID selects keys used for new records.
type Authentication struct {
	Issuer                          string        `mapstructure:"issuer"`
	Audience                        string        `mapstructure:"audience"`
	SigningKeyID                    string        `mapstructure:"signing_key_id"`
	SecretKeyID                     string        `mapstructure:"secret_key_id"`
	PreviousSecretKeyIDs            []string      `mapstructure:"previous_secret_key_ids"`
	AccessTTL                       time.Duration `mapstructure:"access_ttl"`
	RefreshTTL                      time.Duration `mapstructure:"refresh_ttl"`
	SessionIdleTTL                  time.Duration `mapstructure:"session_idle_ttl"`
	SessionAbsoluteTTL              time.Duration `mapstructure:"session_absolute_ttl"`
	RecoveryReceiptTTL              time.Duration `mapstructure:"recovery_receipt_ttl"`
	PasswordResetTTL                time.Duration `mapstructure:"password_reset_ttl"`
	PasswordResetShortWindow        time.Duration `mapstructure:"password_reset_short_window"`
	PasswordResetShortLimit         int           `mapstructure:"password_reset_short_limit"`
	PasswordResetDailyLimit         int           `mapstructure:"password_reset_daily_limit"`
	RecoveryVerificationTTL         time.Duration `mapstructure:"recovery_verification_ttl"`
	RecoveryReauthenticationTTL     time.Duration `mapstructure:"recovery_reauthentication_ttl"`
	RecoveryResendCooldown          time.Duration `mapstructure:"recovery_resend_cooldown"`
	RecoveryCommandReceiptTTL       time.Duration `mapstructure:"recovery_command_receipt_ttl"`
	RecoveryReplacementDailyLimit   int           `mapstructure:"recovery_replacement_daily_limit"`
	RecoveryVerificationHourlyLimit int           `mapstructure:"recovery_verification_hourly_limit"`
	RecoveryVerificationDailyLimit  int           `mapstructure:"recovery_verification_daily_limit"`
	RecoveryTerminalRetention       time.Duration `mapstructure:"recovery_terminal_retention"`
	ReceiptCleanupInterval          time.Duration `mapstructure:"receipt_cleanup_interval"`
	ReceiptCleanupTimeout           time.Duration `mapstructure:"receipt_cleanup_timeout"`
	ReceiptCleanupBatch             int           `mapstructure:"receipt_cleanup_batch"`
	ReceiptCleanupBatches           int           `mapstructure:"receipt_cleanup_batches"`
	RefreshCookieName               string        `mapstructure:"refresh_cookie_name"`
	RefreshCookiePath               string        `mapstructure:"refresh_cookie_path"`
	RefreshCookieSecure             bool          `mapstructure:"refresh_cookie_secure"`
	RefreshCookieSameSite           string        `mapstructure:"refresh_cookie_same_site"`
	AccessCookieName                string        `mapstructure:"access_cookie_name"`
	CSRFCookieName                  string        `mapstructure:"csrf_cookie_name"`
	PreSessionCookieName            string        `mapstructure:"pre_session_cookie_name"`
	PreSessionTTL                   time.Duration `mapstructure:"pre_session_ttl"`
	OAuthLoginTicketCookieName      string        `mapstructure:"oauth_login_ticket_cookie_name"`
	OAuthLoginTicketCookiePath      string        `mapstructure:"oauth_login_ticket_cookie_path"`
	OAuthLinkTicketCookieName       string        `mapstructure:"oauth_link_ticket_cookie_name"`
	OAuthLinkTicketCookiePath       string        `mapstructure:"oauth_link_ticket_cookie_path"`
	OAuthCompletionURL              string        `mapstructure:"oauth_completion_url"`
	BrowserOrigins                  []string      `mapstructure:"browser_origins"`
	MaximumCredentialBytes          int           `mapstructure:"maximum_credential_bytes"`
	MaximumUserAgentBytes           int           `mapstructure:"maximum_user_agent_bytes"`
	TraitOfferTTL                   time.Duration `mapstructure:"trait_offer_ttl"`
}

type JudgeAPIAuthoringCatalogMode string

const (
	// JudgeAPICatalogApprovedRelease makes the API project and validate problem
	// authoring choices from the exact approved release artifact shared with
	// workers. Production API processes must always use this mode.
	JudgeAPICatalogApprovedRelease JudgeAPIAuthoringCatalogMode = "approved_release"
	// JudgeAPICatalogDevelopment exposes only code-owned authoring metadata to a
	// non-production API. It cannot supply worker capabilities or executable
	// image identities and is therefore safe for lightweight local development.
	JudgeAPICatalogDevelopment JudgeAPIAuthoringCatalogMode = "code_owned_development"
)

// Judge is the configuration for the code judge system.
type Judge struct {
	ReleaseID                       string                       `mapstructure:"release_id"`
	APIAuthoringCatalogMode         JudgeAPIAuthoringCatalogMode `mapstructure:"api_authoring_catalog_mode"`
	ReleaseManifestPath             string                       `mapstructure:"release_manifest_path"`
	DockerSocketPath                string                       `mapstructure:"docker_socket_path"`
	StagingRoot                     string                       `mapstructure:"staging_root"`
	MaximumActiveSubmissionsPerUser int                          `mapstructure:"maximum_active_submissions_per_user"`
	MaximumReadyBacklog             int                          `mapstructure:"maximum_ready_backlog"`
	MaximumOldestReadyAge           time.Duration                `mapstructure:"maximum_oldest_ready_age"`
	MinimumFreeDiskBytes            uint64                       `mapstructure:"minimum_free_disk_bytes"`
	AdmissionDiskPath               string                       `mapstructure:"admission_disk_path"`
	WorkerHeartbeatFreshness        time.Duration                `mapstructure:"worker_heartbeat_freshness"`
	DockerImage                     string                       `mapstructure:"docker_image"`
	PoolSize                        int                          `mapstructure:"pool_size"`
	WorkerCount                     int                          `mapstructure:"worker_count"`
	CompileTimeoutMs                int                          `mapstructure:"compile_timeout_ms"`
	// These two values are deployment assertions and must match pkg/judging;
	// the API, database, immutable bundles, and workers share one byte policy.
	MaximumTestInputBytes  int           `mapstructure:"maximum_test_input_bytes"`
	MaximumOutputBytes     int           `mapstructure:"maximum_output_bytes"`
	MaximumDiagnosticBytes int           `mapstructure:"maximum_diagnostic_bytes"`
	NetworkDisabled        bool          `mapstructure:"network_disabled"`
	ContainerMemoryMb      int           `mapstructure:"container_memory_mb"`   // hard per-container memory ceiling (default: 1024)
	SandboxTmpfsSizeMb     int           `mapstructure:"sandbox_tmpfs_size_mb"` // /sandbox tmpfs size (default: 64)
	WorkerIdentityPrefix   string        `mapstructure:"worker_identity_prefix"`
	LeaseDuration          time.Duration `mapstructure:"lease_duration"`
	LeaseHeartbeat         time.Duration `mapstructure:"lease_heartbeat"`
	LeaseRetryFloor        time.Duration `mapstructure:"lease_retry_floor"`
	MaximumAttempts        uint32        `mapstructure:"maximum_attempts"`
}

// Outbox configures the role-owned durable PostgreSQL event dispatchers and
// bounded projection-repair loops. Durations are decoded from human-readable
// config values.
type Outbox struct {
	Name                string        `mapstructure:"name"`
	OwnerPrefix         string        `mapstructure:"owner_prefix"`
	Concurrency         int           `mapstructure:"concurrency"`
	ClaimLimit          int           `mapstructure:"claim_limit"`
	MaxMessageBytes     int           `mapstructure:"max_message_bytes"`
	MaxAttempts         uint32        `mapstructure:"max_attempts"`
	LeaseDuration       time.Duration `mapstructure:"lease_duration"`
	PublishTimeout      time.Duration `mapstructure:"publish_timeout"`
	StoreTimeout        time.Duration `mapstructure:"store_timeout"`
	FinalizeTimeout     time.Duration `mapstructure:"finalize_timeout"`
	PollInterval        time.Duration `mapstructure:"poll_interval"`
	RetryInitial        time.Duration `mapstructure:"retry_initial"`
	RetryMaximum        time.Duration `mapstructure:"retry_maximum"`
	RetryMultiplier     float64       `mapstructure:"retry_multiplier"`
	ReconcileInterval   time.Duration `mapstructure:"reconcile_interval"`
	ReconcileBatch      int           `mapstructure:"reconcile_batch"`
	MaxReconcileBatches int           `mapstructure:"max_reconcile_batches"`
}

// AdminCommand configures the common reviewed-command security window. The
// HMAC key is domain-separated from JWT.Secret by admincommand.
type AdminCommand struct {
	ConfirmationTTL         time.Duration `mapstructure:"confirmation_ttl"`
	RecentAuthenticationTTL time.Duration `mapstructure:"recent_authentication_ttl"`
}

// Operation configures domain-neutral durable operation batch execution.
// Domain batch semantics remain registered in code and never enter config.
type Operation struct {
	OwnerPrefix     string        `mapstructure:"owner_prefix"`
	LeaseDuration   time.Duration `mapstructure:"lease_duration"`
	BatchTimeout    time.Duration `mapstructure:"batch_timeout"`
	RetryInitial    time.Duration `mapstructure:"retry_initial"`
	RetryMaximum    time.Duration `mapstructure:"retry_maximum"`
	MaximumAttempts uint32        `mapstructure:"maximum_attempts"`
}

// Google is the configuration for Google OAuth
type Google struct {
	ClientID     string `mapstructure:"client_id"`
	ClientSecret string `mapstructure:"client_secret"`
	RedirectURL  string `mapstructure:"redirect_url"`
}

// GitHub is the configuration for GitHub OAuth
type GitHub struct {
	ClientID     string `mapstructure:"client_id"`
	ClientSecret string `mapstructure:"client_secret"`
	RedirectURL  string `mapstructure:"redirect_url"`
}

// Resend is the configuration for the Resend email API
type Resend struct {
	APIKey          string `mapstructure:"api_key"`
	FromEmail       string `mapstructure:"from_email"`
	FromName        string `mapstructure:"from_name"`
	ResetURL        string `mapstructure:"reset_url"`
	VerificationURL string `mapstructure:"verification_url"`
}

// SecurityEmail configures the durable, API-owned security-email dispatcher.
// Provider secrets remain in Resend; this section contains bounded worker
// policy and a limit for ordinary JSON payloads stored in the outbox.
type SecurityEmail struct {
	OwnerPrefix         string        `mapstructure:"owner_prefix"`
	PollInterval        time.Duration `mapstructure:"poll_interval"`
	ClaimTimeout        time.Duration `mapstructure:"claim_timeout"`
	DeliveryTimeout     time.Duration `mapstructure:"delivery_timeout"`
	FinalizeTimeout     time.Duration `mapstructure:"finalize_timeout"`
	LeaseDuration       time.Duration `mapstructure:"lease_duration"`
	BatchSize           int           `mapstructure:"batch_size"`
	Concurrency         int           `mapstructure:"concurrency"`
	MaximumAttempts     uint32        `mapstructure:"maximum_attempts"`
	RetryInitial        time.Duration `mapstructure:"retry_initial"`
	RetryMaximum        time.Duration `mapstructure:"retry_maximum"`
	RetryMultiplier     float64       `mapstructure:"retry_multiplier"`
	MaximumPayloadBytes int           `mapstructure:"maximum_payload_bytes"`
}

// FCM is the configuration for Firebase Cloud Messaging
type FCM struct {
	ProjectID          string `mapstructure:"project_id"`
	ServiceAccountPath string `mapstructure:"service_account_path"`
}

type Profile string

const (
	ProfileAPI         Profile = "api"
	ProfileJudgeWorker Profile = "judge-worker"
	ProfileMigrate     Profile = "migrate"
	ProfileOperator    Profile = "operator"
	ProfileAll         Profile = "all"
)

var (
	ErrInvalidConfiguration = errors.New("configuration: invalid configuration")
	ErrInvalidSecretSource  = errors.New("configuration: invalid secret source")
)

// ConfigError reports the invalid field without exposing its value.
type ConfigError struct {
	Field string
}

func (failure *ConfigError) Error() string {
	if failure == nil || failure.Field == "" {
		return ErrInvalidConfiguration.Error()
	}
	return fmt.Sprintf("%s: %s", ErrInvalidConfiguration, failure.Field)
}

func (failure *ConfigError) Unwrap() error {
	return ErrInvalidConfiguration
}

type secretBinding struct {
	field     string
	directEnv string
	fileEnv   string
	profiles  []Profile
}

var secretBindings = []secretBinding{
	{
		field: "database.password", directEnv: "DATABASE_PASSWORD",
		fileEnv: "DATABASE_PASSWORD_FILE",
		profiles: []Profile{
			ProfileAPI, ProfileJudgeWorker, ProfileMigrate,
			ProfileOperator, ProfileAll,
		},
	},
	{
		field: "jwt.secret", directEnv: "JWT_SECRET",
		fileEnv:  "JWT_SECRET_FILE",
		profiles: []Profile{ProfileAPI, ProfileAll},
	},
	{
		field: "google.client_secret", directEnv: "GOOGLE_CLIENT_SECRET",
		fileEnv:  "GOOGLE_CLIENT_SECRET_FILE",
		profiles: []Profile{ProfileAPI, ProfileAll},
	},
	{
		field: "github.client_secret", directEnv: "GITHUB_CLIENT_SECRET",
		fileEnv:  "GITHUB_CLIENT_SECRET_FILE",
		profiles: []Profile{ProfileAPI, ProfileAll},
	},
	{
		field: "resend.api_key", directEnv: "RESEND_API_KEY",
		fileEnv:  "RESEND_API_KEY_FILE",
		profiles: []Profile{ProfileAPI, ProfileAll},
	},
	{
		field: "nats.token", directEnv: "NATS_TOKEN",
		fileEnv:  "NATS_TOKEN_FILE",
		profiles: []Profile{ProfileAPI, ProfileJudgeWorker, ProfileAll},
	},
	{
		field: "temporal.api_key", directEnv: "TEMPORAL_API_KEY",
		fileEnv:  "TEMPORAL_API_KEY_FILE",
		profiles: []Profile{ProfileJudgeWorker, ProfileAll},
	},
	{
		field: "object_storage.secret_key", directEnv: "OBJECT_STORAGE_SECRET_KEY",
		fileEnv:  "OBJECT_STORAGE_SECRET_KEY_FILE",
		profiles: []Profile{ProfileAPI, ProfileJudgeWorker, ProfileAll},
	},
}

// Load reads config/<GO_ENV>.yaml, merges local environment values, and reads
// environment overrides and secrets for the requested process role.
func Load(
	ctx context.Context,
	profile Profile,
	secrets SecretSource,
) (Config, error) {
	if ctx == nil || !profile.valid() || secrets == nil {
		return Config{}, ErrInvalidConfiguration
	}
	if err := ctx.Err(); err != nil {
		return Config{}, err
	}

	configPath, err := configFilePath()
	if err != nil {
		return Config{}, err
	}

	loader := viper.New()
	loader.SetConfigFile(configPath)
	loader.SetConfigType("yaml")
	if err := loader.ReadInConfig(); err != nil {
		return Config{}, fmt.Errorf("read config file %q: %w", configPath, err)
	}
	loader.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	loader.AutomaticEnv()

	var fileConfig Config
	if err := loader.UnmarshalExact(&fileConfig); err != nil {
		return Config{}, fmt.Errorf("decode config file %q: %w", configPath, err)
	}
	production := fileConfig.Server.Mode.IsProd()
	if !production {
		if err := mergeDotEnv(loader, fileConfig.Server.Mode); err != nil {
			return Config{}, err
		}
	}

	for _, binding := range secretBindings {
		if binding.requiredBy(profile) {
			if err := bindSecret(ctx, loader, binding, secrets, production); err != nil {
				return Config{}, err
			}
		}
	}
	for _, binding := range [][2]string{
		{"logger.output", "JUDGIFY_LOG_OUTPUT"},
		{"logger.otlp_endpoint", "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT"},
		{"database.host", "DATABASE_HOST"},
		{"database.port", "DATABASE_PORT"},
		{"database.username", "DATABASE_USERNAME"},
		{"database.database", "DATABASE_DATABASE"},
		{"google.client_id", "GOOGLE_CLIENT_ID"},
		{"github.client_id", "GITHUB_CLIENT_ID"},
		{"observability.version", "JUDGIFY_VERSION"},
		{"observability.trace_endpoint", "OTEL_EXPORTER_OTLP_ENDPOINT"},
		{"resend.from_email", "RESEND_FROM_EMAIL"},
		{"resend.from_name", "RESEND_FROM_NAME"},
		{"resend.reset_url", "RESEND_RESET_URL"},
		{"resend.verification_url", "RESEND_VERIFICATION_URL"},
		{"nats.name", "NATS_NAME"},
		{"object_storage.endpoint", "OBJECT_STORAGE_ENDPOINT"},
		{"object_storage.bucket", "OBJECT_STORAGE_BUCKET"},
		{"object_storage.region", "OBJECT_STORAGE_REGION"},
		{"object_storage.access_key", "OBJECT_STORAGE_ACCESS_KEY"},
		{"object_storage.secure", "OBJECT_STORAGE_SECURE"},
		{"object_storage.cache_directory", "OBJECT_STORAGE_CACHE_DIRECTORY"},
		{"object_storage.cache_maximum_bytes", "OBJECT_STORAGE_CACHE_MAXIMUM_BYTES"},
		{"nats.credentials_file", "NATS_CREDENTIALS_FILE"},
		{"nats.tls", "NATS_TLS"},
		{"nats.root_ca_file", "NATS_ROOT_CA_FILE"},
		{"nats.client_cert_file", "NATS_CLIENT_CERT_FILE"},
		{"nats.client_key_file", "NATS_CLIENT_KEY_FILE"},
		{"nats.connect_timeout", "NATS_CONNECT_TIMEOUT"},
		{"nats.reconnect_wait", "NATS_RECONNECT_WAIT"},
		{"nats.max_reconnects", "NATS_MAX_RECONNECTS"},
		{"nats.jobs.workers", "NATS_JOBS_WORKERS"},
		{"nats.jobs.queue_capacity", "NATS_JOBS_QUEUE_CAPACITY"},
		{"nats.jobs.batch_size", "NATS_JOBS_BATCH_SIZE"},
		{"nats.jobs.max_bytes", "NATS_JOBS_MAX_BYTES"},
		{"nats.jobs.fetch_wait", "NATS_JOBS_FETCH_WAIT"},
		{"nats.jobs.batch_wait", "NATS_JOBS_BATCH_WAIT"},
		{"nats.jobs.ack_wait", "NATS_JOBS_ACK_WAIT"},
		{"nats.jobs.retry_delay", "NATS_JOBS_RETRY_DELAY"},
		{"nats.jobs.progress_interval", "NATS_JOBS_PROGRESS_INTERVAL"},
		{"nats.events.workers", "NATS_EVENTS_WORKERS"},
		{"nats.events.queue_capacity", "NATS_EVENTS_QUEUE_CAPACITY"},
		{"nats.events.batch_size", "NATS_EVENTS_BATCH_SIZE"},
		{"nats.events.max_bytes", "NATS_EVENTS_MAX_BYTES"},
		{"nats.events.fetch_wait", "NATS_EVENTS_FETCH_WAIT"},
		{"nats.events.batch_wait", "NATS_EVENTS_BATCH_WAIT"},
		{"nats.events.ack_wait", "NATS_EVENTS_ACK_WAIT"},
		{"nats.events.retry_delay", "NATS_EVENTS_RETRY_DELAY"},
		{"nats.events.progress_interval", "NATS_EVENTS_PROGRESS_INTERVAL"},
		{"nats.parking.jobs_subject", "NATS_PARKING_JOBS_SUBJECT"},
		{"temporal.address", "TEMPORAL_ADDRESS"},
		{"temporal.namespace", "TEMPORAL_NAMESPACE"},
		{"temporal.tls_enabled", "TEMPORAL_TLS_ENABLED"},
		{"temporal.server_name", "TEMPORAL_SERVER_NAME"},
		{"temporal.ca_file", "TEMPORAL_CA_FILE"},
		{"temporal.cert_file", "TEMPORAL_CERT_FILE"},
		{"temporal.key_file", "TEMPORAL_KEY_FILE"},
		{"temporal.dial_timeout_seconds", "TEMPORAL_DIAL_TIMEOUT_SECONDS"},
		{"temporal_worker.name", "TEMPORAL_WORKER_NAME"},
		{"temporal_worker.task_queue", "TEMPORAL_WORKER_TASK_QUEUE"},
		{"temporal_worker.shutdown_timeout_seconds", "TEMPORAL_WORKER_SHUTDOWN_TIMEOUT_SECONDS"},
	} {
		if err := bindEnvironmentValue(loader, binding[0], binding[1]); err != nil {
			return Config{}, err
		}
	}
	if profile == ProfileAPI || profile == ProfileJudgeWorker || profile == ProfileAll {
		if err := bindEnvironmentValue(loader, "nats.urls", "NATS_URLS"); err != nil {
			return Config{}, err
		}
	}

	var config Config
	if err := loader.Unmarshal(&config); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	return config, nil
}

func configFilePath() (string, error) {
	environment := strings.TrimSpace(os.Getenv(configEnvironment))
	if environment == "" {
		environment = defaultEnvironment
	}
	if environment == "." || environment == ".." ||
		strings.ContainsAny(environment, `/\\`) {
		return "", configInvalid(configEnvironment)
	}
	return filepath.Join("config", environment+".yaml"), nil
}

func mergeDotEnv(loader *viper.Viper, mode Env) error {
	loader.SetConfigFile(".env")
	loader.SetConfigType("env")
	if err := loader.MergeInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) && !os.IsNotExist(err) {
			return fmt.Errorf("%w: environment file", ErrInvalidConfiguration)
		}
	}
	// .env may provide values, but the active mode comes from the process
	// environment or the selected YAML file.
	loader.Set("server.mode", mode)
	return nil
}

func bindSecret(
	ctx context.Context,
	loader *viper.Viper,
	binding secretBinding,
	source SecretSource,
	fileOnly bool,
) error {
	if loader == nil || source == nil || binding.field == "" ||
		binding.directEnv == "" || binding.fileEnv == "" {
		return ErrInvalidConfiguration
	}
	if err := loader.BindEnv(binding.field, binding.directEnv); err != nil {
		return configInvalid(binding.field)
	}
	direct, hasDirect := externalValue(loader, binding.directEnv)
	fileName, hasFile := externalValue(loader, binding.fileEnv)
	if hasDirect && hasFile || fileOnly && hasDirect {
		return configInvalid(binding.field + ".source")
	}
	if hasFile {
		if fileOnly && (!filepath.IsAbs(fileName) || filepath.Clean(fileName) != fileName) {
			return configInvalid(binding.field + ".source")
		}
		value, err := source.Read(ctx, fileName)
		if err != nil {
			return errors.Join(ErrInvalidSecretSource, configInvalid(binding.field))
		}
		loader.Set(binding.field, string(value))
		return nil
	}
	if hasDirect {
		loader.Set(binding.field, direct)
	}
	return nil
}

func bindEnvironmentValue(loader *viper.Viper, key, environmentKey string) error {
	if loader == nil || key == "" || environmentKey == "" {
		return ErrInvalidConfiguration
	}
	if err := loader.BindEnv(key, environmentKey); err != nil {
		return configInvalid(key)
	}
	if value, exists := externalValue(loader, environmentKey); exists {
		loader.Set(key, value)
	}
	return nil
}

func externalValue(loader *viper.Viper, key string) (string, bool) {
	if value, exists := os.LookupEnv(key); exists && value != "" {
		return value, true
	}
	value := loader.GetString(key)
	return value, value != ""
}

func configInvalid(field string) error {
	return &ConfigError{Field: field}
}

func (profile Profile) valid() bool {
	switch profile {
	case ProfileAPI, ProfileJudgeWorker, ProfileMigrate, ProfileOperator, ProfileAll:
		return true
	default:
		return false
	}
}

func (binding secretBinding) requiredBy(profile Profile) bool {
	for _, candidate := range binding.profiles {
		if candidate == profile {
			return true
		}
	}
	return false
}
