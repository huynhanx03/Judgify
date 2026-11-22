package configuration

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSelectsConfigFromGOENV(t *testing.T) {
	root := prepareLocalConfig(t)
	selected := filepath.Join(root, "config", "staging.yaml")
	raw, err := os.ReadFile(filepath.Join(root, "config", "local.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	content := strings.Replace(string(raw), "port: 8000", "port: 8123", 1)
	if err := os.WriteFile(selected, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GO_ENV", "staging")
	t.Chdir(root)

	config, err := Load(context.Background(), ProfileMigrate, OSFileSecretSource{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if config.Server.Port != 8123 {
		t.Fatalf("server port = %d, want 8123 from config/staging.yaml", config.Server.Port)
	}
}

func TestLoadDefaultsGOENVToLocal(t *testing.T) {
	root := prepareLocalConfig(t)
	t.Setenv("GO_ENV", "")
	t.Chdir(root)

	config, err := Load(context.Background(), ProfileMigrate, OSFileSecretSource{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if config.Database.Host != "127.0.0.1" {
		t.Fatalf("database host = %q, want dotenv override from local config", config.Database.Host)
	}
}

func TestLoadRejectsUnknownYAMLKeys(t *testing.T) {
	root := prepareLocalConfig(t)
	path := filepath.Join(root, "config", "local.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, []byte("\nunknown_setting: true\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	if _, err := Load(context.Background(), ProfileMigrate, OSFileSecretSource{}); err == nil {
		t.Fatal("Load() accepted an unknown YAML key")
	}
}

func TestLoadUsesServerModeForProductionSecretsAndDotenv(t *testing.T) {
	root := prepareLocalConfig(t)
	secretPath := filepath.Join(root, "database-password")
	if err := os.WriteFile(secretPath, []byte("production-database-password"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GO_ENV", "local")
	t.Setenv("SERVER_MODE", "prod")
	t.Setenv("LOGGER_LOG_LEVEL", "info")
	t.Setenv("DATABASE_PASSWORD_FILE", secretPath)
	t.Chdir(root)

	config, err := Load(context.Background(), ProfileMigrate, OSFileSecretSource{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !config.Server.Mode.IsProd() {
		t.Fatalf("server mode = %q, want prod from SERVER_MODE", config.Server.Mode)
	}
	if config.Database.Host != "localhost" {
		t.Fatalf("database host = %q, want YAML value because production skips .env", config.Database.Host)
	}
}

func prepareLocalConfig(t *testing.T) string {
	t.Helper()
	config, err := os.ReadFile("../../../config/local.yaml")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "config"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "config/local.yaml"), config, 0o600); err != nil {
		t.Fatal(err)
	}
	dotenv := []byte("DATABASE_HOST=127.0.0.1\nDATABASE_PORT=55199\nDATABASE_USERNAME=audit_user\nDATABASE_DATABASE=audit_database\nDATABASE_PASSWORD=local-diagnostic-password-123456789\n")
	if err := os.WriteFile(filepath.Join(root, ".env"), dotenv, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"GO_ENV", "DATABASE_HOST", "DATABASE_PORT", "DATABASE_USERNAME", "DATABASE_DATABASE",
		"DATABASE_PASSWORD", "DATABASE_PASSWORD_FILE", "JWT_SECRET", "JWT_SECRET_FILE",
		"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "GOOGLE_CLIENT_SECRET_FILE",
		"GITHUB_CLIENT_ID", "GITHUB_CLIENT_SECRET", "GITHUB_CLIENT_SECRET_FILE",
		"RESEND_API_KEY", "RESEND_API_KEY_FILE", "RESEND_FROM_EMAIL", "RESEND_FROM_NAME",
		"RESEND_RESET_URL", "RESEND_VERIFICATION_URL", "RESEND_INVITATION_URL", "JUDGIFY_VERSION",
	} {
		t.Setenv(key, "")
	}
	return root
}
