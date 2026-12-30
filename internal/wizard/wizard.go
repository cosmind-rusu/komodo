package wizard

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/AlecAivazis/survey/v2"
)

// ServerConfig representa la configuración del servidor
type ServerConfig struct {
	Domain            string
	AuthToken         string
	HTTPPort          string
	HTTPSEnabled      bool
	HTTPSPort         string
	ACMEEmail         string
	ControlPort       string
	MaxConnsPerIP     string
	ControlListenAddr string
	HTTPListenAddr    string
	HTTPSListenAddr   string
	ControlTLSMode    string
	ControlTLSCert    string
	ControlTLSKey     string
	HTTPSTLSCert      string
	HTTPSTLSKey       string
	InsecureMode      string
}

// ClientConfig representa la configuración del cliente
type ClientConfig struct {
	Server         string
	AuthToken      string
	Subdomain      string
	ControlTLSMode string
	TLSServerName  string
	TLSCAFile      string
	InsecureMode   string
}

const komodoLogoGreen = "\033[38;5;84m"
const komodoLogoReset = "\033[0m"
const komodoLogoBold = "\033[1m"
const komodoLogoGray = "\033[38;5;245m"

func komodoPrintLogo() {
	fmt.Println(komodoLogoGreen + komodoLogoBold + "  Komodo Tunnel" + komodoLogoReset)
}

// KomodoRunServerWizard ejecuta el wizard interactivo para configurar komodo-server
func KomodoRunServerWizard() (*ServerConfig, error) {
	komodoPrintLogo()
	fmt.Println(komodoLogoBold + "  Configuración del servidor" + komodoLogoReset)
	fmt.Println(komodoLogoGray + "  Responde unas preguntas y estarás listo." + komodoLogoReset)
	fmt.Println()

	komodoCfg := &ServerConfig{
		HTTPPort:          "8080",
		HTTPSPort:         "443",
		ControlPort:       "7000",
		MaxConnsPerIP:     "5",
		ControlListenAddr: "0.0.0.0:7000",
		HTTPListenAddr:    "0.0.0.0:8080",
		HTTPSListenAddr:   "0.0.0.0:443",
		ControlTLSMode:    "tls",
	}

	// Paso 1: Dominio
	fmt.Println(komodoLogoGray + "  [1/3] Dominio" + komodoLogoReset)
	if komodoErr := survey.AskOne(&survey.Input{
		Message: "Tu dominio (ej: miapp.com):",
		Help:    "Los túneles serán como abc123.tudominio.com\nUsa 'localhost' para pruebas locales",
		Default: "localhost",
	}, &komodoCfg.Domain, survey.WithValidator(survey.Required)); komodoErr != nil {
		return nil, komodoErr
	}
	fmt.Println()

	// Paso 2: Token de autenticación
	fmt.Println(komodoLogoGray + "  [2/3] Seguridad" + komodoLogoReset)

	// Siempre generar token automáticamente para simplificar
	komodoToken, komodoErr := komodoGenerateSecureToken()
	if komodoErr != nil {
		return nil, fmt.Errorf("error generando token: %w", komodoErr)
	}
	komodoCfg.AuthToken = komodoToken

	fmt.Println()
	fmt.Println(komodoLogoGreen + "  ✓" + komodoLogoReset + " Token generado automáticamente:")
	fmt.Println()
	fmt.Println(komodoLogoBold + "    " + komodoToken + komodoLogoReset)
	fmt.Println()
	fmt.Println(komodoLogoGray + "    └─ Copia este token, lo necesitarás en tu ordenador" + komodoLogoReset)
	fmt.Println()

	// Paso 3: HTTPS
	fmt.Println(komodoLogoGray + "  [3/3] HTTPS" + komodoLogoReset)
	if komodoCfg.Domain != "localhost" {
		if komodoErr := survey.AskOne(&survey.Confirm{
			Message: "¿Activar HTTPS automático?",
			Help:    "Certificado gratis con Let's Encrypt. Requiere puertos 80 y 443 abiertos.",
			Default: true,
		}, &komodoCfg.HTTPSEnabled); komodoErr != nil {
			return nil, komodoErr
		}

		if komodoCfg.HTTPSEnabled {
			komodoCfg.HTTPPort = "80"
			komodoCfg.HTTPListenAddr = "0.0.0.0:80"
			if komodoErr := survey.AskOne(&survey.Input{
				Message: "Tu email (para avisos de certificado):",
				Help:    "Opcional. Let's Encrypt te avisará si el certificado va a caducar.",
			}, &komodoCfg.ACMEEmail); komodoErr != nil {
				return nil, komodoErr
			}
		} else {
			fmt.Println(komodoLogoGray + "  Sin ACME, HTTPS y el canal de control necesitan un certificado TLS firmado." + komodoLogoReset)
			if komodoErr := survey.AskOne(&survey.Input{Message: "Ruta del certificado TLS:"}, &komodoCfg.ControlTLSCert, survey.WithValidator(survey.Required)); komodoErr != nil {
				return nil, komodoErr
			}
			if komodoErr := survey.AskOne(&survey.Input{Message: "Ruta de la clave privada TLS:"}, &komodoCfg.ControlTLSKey, survey.WithValidator(survey.Required)); komodoErr != nil {
				return nil, komodoErr
			}
			komodoCfg.HTTPSEnabled = true
			komodoCfg.HTTPPort = "80"
			komodoCfg.HTTPListenAddr = "0.0.0.0:80"
			komodoCfg.HTTPSTLSCert = komodoCfg.ControlTLSCert
			komodoCfg.HTTPSTLSKey = komodoCfg.ControlTLSKey
		}
	} else {
		komodoCfg.ControlListenAddr = "127.0.0.1:7000"
		komodoCfg.HTTPListenAddr = "127.0.0.1:8080"
		komodoCfg.HTTPSListenAddr = "127.0.0.1:443"
		komodoCfg.ControlTLSMode = "plaintext"
		komodoCfg.InsecureMode = "loopback"
		fmt.Println(komodoLogoGray + "  Desarrollo local explícito: loopback y plaintext." + komodoLogoReset)
	}
	fmt.Println()

	// Guardar automáticamente - es lo más sencillo
	if komodoErr := komodoSaveServerEnv(komodoCfg); komodoErr != nil {
		fmt.Printf(komodoLogoGreen+"  ⚠"+komodoLogoReset+" No se pudo guardar la configuración: %v\n", komodoErr)
	} else {
		fmt.Println(komodoLogoGreen + "  ✓" + komodoLogoReset + " Configuración guardada en tu perfil de usuario")
	}

	// Resumen final
	fmt.Println()
	fmt.Println(komodoLogoBold + "  ¡Listo! Tu servidor está configurado." + komodoLogoReset)
	fmt.Println()
	fmt.Println(komodoLogoGray + "  Próximos pasos:" + komodoLogoReset)
	fmt.Println("  1. En tu ordenador, ejecuta: " + komodoLogoBold + "komodo --setup" + komodoLogoReset)
	fmt.Println("  2. Pega el token cuando te lo pida")
	fmt.Println("  3. Luego solo: " + komodoLogoBold + "komodo 3000" + komodoLogoReset + " (o el puerto de tu app)")
	fmt.Println()

	return komodoCfg, nil
}

// KomodoRunClientWizard ejecuta el wizard interactivo para configurar komodo
func KomodoRunClientWizard() (*ClientConfig, error) {
	komodoPrintLogo()
	fmt.Println(komodoLogoBold + "  Conectar a tu servidor" + komodoLogoReset)
	fmt.Println(komodoLogoGray + "  3 pasos y listo." + komodoLogoReset)
	fmt.Println()

	komodoCfg := &ClientConfig{ControlTLSMode: "tls"}

	// Paso 1: Servidor
	fmt.Println(komodoLogoGray + "  [1/3] Servidor" + komodoLogoReset)
	if komodoErr := survey.AskOne(&survey.Input{
		Message: "Dirección de tu servidor:",
		Help:    "El dominio o IP donde instalaste komodo-server\nEjemplo: miapp.com:7000 o 123.45.67.89:7000",
		Default: "localhost:7000",
	}, &komodoCfg.Server, survey.WithValidator(survey.Required)); komodoErr != nil {
		return nil, komodoErr
	}
	if komodoLoopbackServer(komodoCfg.Server) {
		komodoCfg.ControlTLSMode = "plaintext"
		komodoCfg.InsecureMode = "loopback"
	}
	fmt.Println()

	// Paso 2: Token
	fmt.Println(komodoLogoGray + "  [2/3] Token" + komodoLogoReset)
	if komodoErr := survey.AskOne(&survey.Input{
		Message: "Pega el token del servidor:",
		Help:    "Obligatorio fuera de loopback. Solo el desarrollo local explícito puede dejarlo vacío.",
	}, &komodoCfg.AuthToken); komodoErr != nil {
		return nil, komodoErr
	}
	if komodoCfg.AuthToken == "" && komodoCfg.InsecureMode != "loopback" {
		return nil, fmt.Errorf("el token es obligatorio para servidores fuera de loopback")
	}
	fmt.Println()

	// Paso 3: Subdominio fijo (opcional)
	fmt.Println(komodoLogoGray + "  [3/3] Subdominio (opcional)" + komodoLogoReset)
	if komodoErr := survey.AskOne(&survey.Input{
		Message: "Subdominio fijo (vacío = aleatorio cada vez):",
		Help:    "Ej: 'miapp' → miapp.tudominio.com siempre\nDeja vacío para un ID aleatorio diferente cada vez.",
	}, &komodoCfg.Subdomain); komodoErr != nil {
		return nil, komodoErr
	}
	fmt.Println()

	// Guardar automáticamente
	if komodoErr := komodoSaveClientEnv(komodoCfg); komodoErr != nil {
		fmt.Printf(komodoLogoGreen+"  ⚠"+komodoLogoReset+" No se pudo guardar la configuración: %v\n", komodoErr)
	} else {
		fmt.Println(komodoLogoGreen + "  ✓" + komodoLogoReset + " Configuración guardada en tu perfil de usuario")
	}

	// Resumen final
	fmt.Println()
	fmt.Println(komodoLogoBold + "  ¡Listo!" + komodoLogoReset + " Ahora solo ejecuta:")
	fmt.Println()
	if komodoCfg.Subdomain != "" {
		fmt.Println("    " + komodoLogoBold + "komodo 3000" + komodoLogoReset + komodoLogoGray + "   (o el puerto de tu app)" + komodoLogoReset)
		fmt.Println(komodoLogoGray + "    Tu URL será siempre: " + komodoCfg.Subdomain + ".tudominio.com" + komodoLogoReset)
	} else {
		fmt.Println("    " + komodoLogoBold + "komodo 3000" + komodoLogoReset + komodoLogoGray + "   (o el puerto de tu app)" + komodoLogoReset)
	}
	fmt.Println()

	return komodoCfg, nil
}

func komodoGenerateSecureToken() (string, error) {
	komodoB := make([]byte, 32)
	if _, komodoErr := rand.Read(komodoB); komodoErr != nil {
		return "", komodoErr
	}
	return hex.EncodeToString(komodoB), nil
}

// komodoConfigPath is the legacy shared file, read only for migration.
func komodoConfigPath() string {
	return filepath.Join(komodoConfigBase(), "komodo", "config.json")
}

func komodoRoleConfigPath(komodoRole string) string {
	return filepath.Join(komodoConfigBase(), "komodo", komodoRole+".json")
}

func komodoConfigBase() string {
	if runtime.GOOS == "windows" {
		if komodoBase := os.Getenv("APPDATA"); komodoBase != "" {
			return komodoBase
		}
		return os.Getenv("USERPROFILE")
	}
	if komodoBase := os.Getenv("HOME"); komodoBase != "" {
		return komodoBase
	}
	return "."
}

func komodoEnsureConfigDir(komodoPath string) error {
	return os.MkdirAll(filepath.Dir(komodoPath), 0755)
}

func komodoSaveServerEnv(komodoCfg *ServerConfig) error {
	komodoData := map[string]string{
		"KOMODO_DOMAIN":              komodoCfg.Domain,
		"KOMODO_AUTH_TOKEN":          komodoCfg.AuthToken,
		"KOMODO_CONTROL_PORT":        komodoCfg.ControlPort,
		"KOMODO_HTTP_PORT":           komodoCfg.HTTPPort,
		"KOMODO_HTTPS_PORT":          komodoCfg.HTTPSPort,
		"KOMODO_ACME_EMAIL":          komodoCfg.ACMEEmail,
		"KOMODO_MAX_CONNS_PER_IP":    komodoCfg.MaxConnsPerIP,
		"KOMODO_CONTROL_LISTEN_ADDR": komodoCfg.ControlListenAddr,
		"KOMODO_HTTP_LISTEN_ADDR":    komodoCfg.HTTPListenAddr,
		"KOMODO_HTTPS_LISTEN_ADDR":   komodoCfg.HTTPSListenAddr,
		"KOMODO_CONTROL_TLS_MODE":    komodoCfg.ControlTLSMode,
		"KOMODO_CONTROL_TLS_CERT":    komodoCfg.ControlTLSCert,
		"KOMODO_CONTROL_TLS_KEY":     komodoCfg.ControlTLSKey,
		"KOMODO_HTTPS_TLS_CERT":      komodoCfg.HTTPSTLSCert,
		"KOMODO_HTTPS_TLS_KEY":       komodoCfg.HTTPSTLSKey,
		"KOMODO_INSECURE_MODE":       komodoCfg.InsecureMode,
	}
	if komodoCfg.HTTPSEnabled {
		komodoData["KOMODO_HTTPS"] = "true"
	} else {
		komodoData["KOMODO_HTTPS"] = "false"
	}
	return komodoWriteRoleConfig("server", komodoData)
}

func komodoSaveClientEnv(komodoCfg *ClientConfig) error {
	return komodoWriteRoleConfig("client", map[string]string{
		"KOMODO_SERVER":           komodoCfg.Server,
		"KOMODO_AUTH_TOKEN":       komodoCfg.AuthToken,
		"KOMODO_SUBDOMAIN":        komodoCfg.Subdomain,
		"KOMODO_CONTROL_TLS_MODE": komodoCfg.ControlTLSMode,
		"KOMODO_TLS_SERVER_NAME":  komodoCfg.TLSServerName,
		"KOMODO_TLS_CA_FILE":      komodoCfg.TLSCAFile,
		"KOMODO_INSECURE_MODE":    komodoCfg.InsecureMode,
	})
}

func komodoWriteRoleConfig(komodoRole string, komodoValues map[string]string) error {
	komodoPath := komodoRoleConfigPath(komodoRole)
	if komodoErr := komodoEnsureConfigDir(komodoPath); komodoErr != nil {
		return komodoErr
	}
	komodoData, komodoErr := json.MarshalIndent(komodoValues, "", "  ")
	if komodoErr != nil {
		return komodoErr
	}
	return os.WriteFile(komodoPath, komodoData, 0600)
}

var komodoServerEnvKeys = map[string]bool{
	"KOMODO_DOMAIN": true, "KOMODO_AUTH_TOKEN": true, "KOMODO_CONTROL_PORT": true,
	"KOMODO_HTTP_PORT": true, "KOMODO_HTTPS": true, "KOMODO_HTTPS_PORT": true,
	"KOMODO_ACME_EMAIL": true, "KOMODO_ACME_CACHE": true, "KOMODO_MAX_CONNS_PER_IP": true,
	"KOMODO_CONN_RATE_PER_MIN": true, "KOMODO_TCP_PORT_RANGE": true,
	"KOMODO_CONTROL_LISTEN_ADDR": true, "KOMODO_HTTP_LISTEN_ADDR": true,
	"KOMODO_HTTPS_LISTEN_ADDR": true, "KOMODO_CONTROL_TLS_MODE": true,
	"KOMODO_CONTROL_TLS_CERT": true, "KOMODO_CONTROL_TLS_KEY": true,
	"KOMODO_HTTPS_TLS_CERT": true, "KOMODO_HTTPS_TLS_KEY": true,
	"KOMODO_CONTROL_LISTEN_HOST": true, "KOMODO_HTTP_LISTEN_HOST": true,
	"KOMODO_HTTPS_LISTEN_HOST": true, "KOMODO_PUBLIC_HTTP_PORT": true,
	"KOMODO_PUBLIC_HTTPS_PORT": true, "KOMODO_MAX_CONTROL_CONNS": true,
	"KOMODO_MAX_PUBLIC_HTTP_CONNS": true, "KOMODO_MAX_PUBLIC_TCP_CONNS": true,
	"KOMODO_MAX_STREAMS": true, "KOMODO_MAX_STREAMS_PER_TUNNEL": true,
	"KOMODO_HANDSHAKE_TIMEOUT": true,
	"KOMODO_SHUTDOWN_TIMEOUT":  true, "KOMODO_TCP_LISTEN_HOST": true,
	"KOMODO_INSECURE_MODE": true,
}

var komodoClientEnvKeys = map[string]bool{
	"KOMODO_SERVER": true, "KOMODO_AUTH_TOKEN": true, "KOMODO_SUBDOMAIN": true,
	"KOMODO_CONTROL_TLS_MODE": true, "KOMODO_TLS_SERVER_NAME": true,
	"KOMODO_TLS_CA_FILE": true, "KOMODO_INSECURE_MODE": true,
	"KOMODO_HANDSHAKE_TIMEOUT": true, "KOMODO_HTTP_PORT": true,
}

func KomodoLoadServerEnvFile() {
	komodoLoadRoleEnv("server", komodoServerEnvKeys)
}

func KomodoLoadClientEnvFile() {
	komodoLoadRoleEnv("client", komodoClientEnvKeys)
}

func komodoLoadRoleEnv(komodoRole string, komodoAllowed map[string]bool) {
	// Each source fills only keys still empty after the higher-priority sources.
	komodoLoadJSONConfig(komodoRoleConfigPath(komodoRole), komodoAllowed)
	komodoLoadJSONConfig(komodoConfigPath(), komodoAllowed)
	komodoLoadDotEnv()
}

// KomodoLoadEnvFile retains the legacy loader for callers that have not selected a role.
func KomodoLoadEnvFile() {
	if komodoLoadJSONConfig(komodoConfigPath(), nil) {
		return
	}
	komodoLoadDotEnv()
}

func komodoLoadJSONConfig(komodoPath string, komodoAllowed map[string]bool) bool {
	komodoData, komodoErr := os.ReadFile(komodoPath)
	if komodoErr != nil {
		return false
	}
	var komodoValues map[string]string
	if json.Unmarshal(komodoData, &komodoValues) != nil {
		return false
	}
	for komodoKey, komodoValue := range komodoValues {
		if (komodoAllowed == nil || komodoAllowed[komodoKey]) && os.Getenv(komodoKey) == "" {
			_ = os.Setenv(komodoKey, komodoValue)
		}
	}
	return true
}

func komodoLoadDotEnv() {
	komodoEnvPath := ".env"
	if komodoExe, komodoErr := os.Executable(); komodoErr == nil {
		komodoAltPath := filepath.Join(filepath.Dir(komodoExe), ".env")
		if _, komodoErr := os.Stat(komodoAltPath); komodoErr == nil {
			komodoEnvPath = komodoAltPath
		}
	}
	komodoData, komodoErr := os.ReadFile(komodoEnvPath)
	if komodoErr != nil {
		return
	}
	for _, komodoLine := range strings.Split(string(komodoData), "\n") {
		komodoLine = strings.TrimSpace(komodoLine)
		if komodoLine == "" || strings.HasPrefix(komodoLine, "#") {
			continue
		}
		komodoParts := strings.SplitN(komodoLine, "=", 2)
		if len(komodoParts) == 2 {
			komodoKey := strings.TrimSpace(komodoParts[0])
			komodoValue := strings.TrimSpace(komodoParts[1])
			if os.Getenv(komodoKey) == "" {
				_ = os.Setenv(komodoKey, komodoValue)
			}
		}
	}
}

func komodoLoopbackServer(komodoAddr string) bool {
	komodoHost, _, komodoErr := net.SplitHostPort(komodoAddr)
	if komodoErr != nil {
		return false
	}
	komodoHost = strings.TrimSuffix(strings.ToLower(strings.Trim(komodoHost, "[]")), ".")
	if komodoHost == "localhost" || strings.HasSuffix(komodoHost, ".localhost") {
		return true
	}
	komodoIp := net.ParseIP(komodoHost)
	return komodoIp != nil && komodoIp.IsLoopback()
}

// KomodoShouldRunWizard determina si debemos mostrar el wizard interactivo
func KomodoShouldRunWizard(komodoArgs []string) bool {
	// Si hay argumentos -h, --help, etc., no wizard
	for _, komodoArg := range komodoArgs {
		if strings.HasPrefix(komodoArg, "-") {
			return false
		}
	}
	return true
}
