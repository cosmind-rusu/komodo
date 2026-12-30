package wizard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKomodoGenerateSecureToken(komodoT *testing.T) {
	komodoToken, komodoErr := komodoGenerateSecureToken()
	if komodoErr != nil {
		komodoT.Fatalf("unexpected error: %v", komodoErr)
	}
	if len(komodoToken) != 64 {
		komodoT.Fatalf("expected token length 64, got %d", len(komodoToken))
	}
	for _, komodoC := range komodoToken {
		if !((komodoC >= '0' && komodoC <= '9') || (komodoC >= 'a' && komodoC <= 'f')) {
			komodoT.Fatalf("token contains invalid character: %c", komodoC)
		}
	}
}

func TestKomodoLoadEnvFile(komodoT *testing.T) {
	// Crear un .env temporal
	komodoTmpDir := komodoT.TempDir()
	komodoEnvFile := filepath.Join(komodoTmpDir, ".env")
	komodoContent := `KOMODO_SERVER=test.com:7000
KOMODO_AUTH_TOKEN=abc123
# comentario
KOMODO_DOMAIN=example.com
`
	if komodoErr := os.WriteFile(komodoEnvFile, []byte(komodoContent), 0644); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}

	// Cambiar al directorio temporal
	komodoOrigDir, _ := os.Getwd()
	os.Chdir(komodoTmpDir)
	defer os.Chdir(komodoOrigDir)

	// Limpiar variables antes de cargar
	os.Unsetenv("KOMODO_SERVER")
	os.Unsetenv("KOMODO_AUTH_TOKEN")
	os.Unsetenv("KOMODO_DOMAIN")

	KomodoLoadEnvFile()

	if os.Getenv("KOMODO_SERVER") != "test.com:7000" {
		komodoT.Errorf("expected KOMODO_SERVER=test.com:7000, got %s", os.Getenv("KOMODO_SERVER"))
	}
	if os.Getenv("KOMODO_AUTH_TOKEN") != "abc123" {
		komodoT.Errorf("expected KOMODO_AUTH_TOKEN=abc123, got %s", os.Getenv("KOMODO_AUTH_TOKEN"))
	}
	if os.Getenv("KOMODO_DOMAIN") != "example.com" {
		komodoT.Errorf("expected KOMODO_DOMAIN=example.com, got %s", os.Getenv("KOMODO_DOMAIN"))
	}
}

func TestKomodoHumanServerErrorMapping(komodoT *testing.T) {
	// Esta función está en cmd/komodo/main.go, no en wizard.
	// Dejamos placeholder para recordar que los tests de integración
	// del cliente deberían ir en su propio paquete.
}

func TestKomodoConfigPath(komodoT *testing.T) {
	komodoP := komodoConfigPath()
	if !strings.Contains(komodoP, "komodo") {
		komodoT.Errorf("expected config path to contain 'komodo', got %s", komodoP)
	}
	if !strings.HasSuffix(komodoP, "config.json") {
		komodoT.Errorf("expected config path to end with config.json, got %s", komodoP)
	}
}

func TestKomodoRoleConfigsRemainSeparate(komodoT *testing.T) {
	komodoTmpDir := komodoT.TempDir()
	komodoT.Setenv("APPDATA", komodoTmpDir)
	komodoT.Setenv("USERPROFILE", komodoTmpDir)
	komodoT.Setenv("HOME", komodoTmpDir)
	komodoOrigDir, _ := os.Getwd()
	if komodoErr := os.Chdir(komodoTmpDir); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	defer os.Chdir(komodoOrigDir)

	komodoServer := &ServerConfig{
		Domain: "example.com", AuthToken: "server-token", ControlPort: "7000",
		HTTPPort: "80", HTTPSPort: "443", ControlTLSMode: "tls",
		ControlListenAddr: "0.0.0.0:7000", HTTPListenAddr: "0.0.0.0:80",
	}
	komodoClient := &ClientConfig{
		Server: "example.com:7000", AuthToken: "server-token",
		ControlTLSMode: "tls", TLSServerName: "example.com",
	}
	if komodoErr := komodoSaveServerEnv(komodoServer); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	if komodoErr := komodoSaveClientEnv(komodoClient); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	if _, komodoErr := os.Stat(komodoRoleConfigPath("server")); komodoErr != nil {
		komodoT.Fatalf("server config missing: %v", komodoErr)
	}
	if _, komodoErr := os.Stat(komodoRoleConfigPath("client")); komodoErr != nil {
		komodoT.Fatalf("client config missing: %v", komodoErr)
	}
	if _, komodoErr := os.Stat(komodoConfigPath()); !os.IsNotExist(komodoErr) {
		komodoT.Fatal("new wizard overwrote the legacy shared config")
	}

	for _, komodoKey := range []string{"KOMODO_DOMAIN", "KOMODO_SERVER", "KOMODO_AUTH_TOKEN", "KOMODO_CONTROL_TLS_MODE", "KOMODO_TLS_SERVER_NAME"} {
		komodoT.Setenv(komodoKey, "")
	}
	KomodoLoadClientEnvFile()
	if komodoGot := os.Getenv("KOMODO_SERVER"); komodoGot != "example.com:7000" {
		komodoT.Fatalf("client server = %q", komodoGot)
	}
	if komodoGot := os.Getenv("KOMODO_DOMAIN"); komodoGot != "" {
		komodoT.Fatalf("client loader imported server domain %q", komodoGot)
	}
	KomodoLoadServerEnvFile()
	if komodoGot := os.Getenv("KOMODO_DOMAIN"); komodoGot != "example.com" {
		komodoT.Fatalf("server domain = %q", komodoGot)
	}
}

func TestKomodoLegacyConfigMigratesByRoleWithoutOverwrite(komodoT *testing.T) {
	komodoTmpDir := komodoT.TempDir()
	komodoT.Setenv("APPDATA", komodoTmpDir)
	komodoT.Setenv("USERPROFILE", komodoTmpDir)
	komodoT.Setenv("HOME", komodoTmpDir)
	komodoOrigDir, _ := os.Getwd()
	if komodoErr := os.Chdir(komodoTmpDir); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	defer os.Chdir(komodoOrigDir)
	komodoLegacy := filepath.Join(komodoTmpDir, "komodo", "config.json")
	if komodoErr := os.MkdirAll(filepath.Dir(komodoLegacy), 0755); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoContent := `{"KOMODO_DOMAIN":"legacy.example","KOMODO_SERVER":"legacy.example:7000","KOMODO_AUTH_TOKEN":"legacy-token"}`
	if komodoErr := os.WriteFile(komodoLegacy, []byte(komodoContent), 0600); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	for _, komodoKey := range []string{"KOMODO_DOMAIN", "KOMODO_SERVER", "KOMODO_AUTH_TOKEN"} {
		komodoT.Setenv(komodoKey, "")
	}
	KomodoLoadClientEnvFile()
	if komodoGot := os.Getenv("KOMODO_SERVER"); komodoGot != "legacy.example:7000" {
		komodoT.Fatalf("legacy client server = %q", komodoGot)
	}
	if komodoGot := os.Getenv("KOMODO_DOMAIN"); komodoGot != "" {
		komodoT.Fatalf("client loader imported legacy server domain %q", komodoGot)
	}
	KomodoLoadServerEnvFile()
	if komodoGot := os.Getenv("KOMODO_DOMAIN"); komodoGot != "legacy.example" {
		komodoT.Fatalf("legacy server domain = %q", komodoGot)
	}
	komodoGot, komodoErr := os.ReadFile(komodoLegacy)
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	if string(komodoGot) != komodoContent {
		komodoT.Fatal("legacy config was modified during migration read")
	}
}
