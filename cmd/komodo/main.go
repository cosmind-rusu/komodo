package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"github.com/cosmind-rusu/komodo/internal/wizard"
	"github.com/hashicorp/yamux"
)

var (
	komodoVersion = "dev"
	komodoCommit  = "none"
	komodoDate    = "unknown"
)

const komodoDefaultServer = "localhost:7000"

func komodoProbeLocalPort(komodoPort string) error {
	komodoProbe, komodoErr := net.DialTimeout("tcp", "localhost:"+komodoPort, 2*time.Second)
	if komodoErr != nil {
		return komodoErr
	}
	return komodoProbe.Close()
}

func main() {
	// Flags
	komodoShowHelp := flag.Bool("h", false, "Mostrar ayuda")
	komodoShowVersion := flag.Bool("v", false, "Mostrar versión")
	komodoSetupMode := flag.Bool("setup", false, "Ejecutar wizard de configuración")
	komodoSubFlag := flag.String("sub", "", "Subdominio fijo (ej: myapp → myapp.tudominio.com)")
	komodoTcpMode := flag.Bool("tcp", false, "Túnel TCP puro (no HTTP)")
	flag.Parse()

	if *komodoShowHelp {
		komodoPrintClientHelp()
		return
	}
	if *komodoShowVersion {
		fmt.Println("komodo " + komodoVersion)
		return
	}

	wizard.KomodoLoadClientEnvFile()
	komodoNeedsSetup := *komodoSetupMode || (os.Getenv("KOMODO_SERVER") == "" && komodoIsInteractive() && flag.NArg() == 0)
	if komodoNeedsSetup {
		komodoWizCfg, komodoErr := wizard.KomodoRunClientWizard()
		if komodoErr != nil {
			fmt.Fprintf(os.Stderr, "\nError: %v\n", komodoErr)
			os.Exit(1)
		}
		komodoApplyClientWizardConfig(komodoWizCfg)
		fmt.Println()
	}

	// Obtener puertos
	var komodoPorts []string
	if flag.NArg() >= 1 {
		komodoPorts = flag.Args()
	} else {
		if komodoIsInteractive() {
			var komodoPort string
			fmt.Print("  Puerto de tu app local: ")
			fmt.Scanln(&komodoPort)
			if komodoPort != "" {
				komodoPorts = []string{komodoPort}
			}
		}
		if len(komodoPorts) == 0 {
			fmt.Println("Uso: komodo <puerto> [puerto2 ...]")
			fmt.Println("Ejemplo: komodo 3000")
			fmt.Println("         komodo 3000 4000 5000")
			os.Exit(1)
		}
	}

	// Validar que las apps locales estén corriendo antes de conectar al servidor
	for _, komodoP := range komodoPorts {
		if komodoErr := komodoProbeLocalPort(komodoP); komodoErr != nil {
			fmt.Fprintf(os.Stderr, "\n  No encuentro nada en el puerto %s de tu ordenador.\n", komodoP)
			fmt.Fprintf(os.Stderr, "  ¿Has arrancado tu programa?\n\n")
			os.Exit(1)
		}
	}

	komodoServerAddr := komodoEnvOr("KOMODO_SERVER", komodoDefaultServer)
	komodoAuthToken := os.Getenv("KOMODO_AUTH_TOKEN")
	komodoSubdomain := *komodoSubFlag
	if komodoSubdomain == "" {
		komodoSubdomain = os.Getenv("KOMODO_SUBDOMAIN")
	}

	type tunnelResult struct {
		port       string
		publicURL  string
		session    *yamux.Session
		subdomain  string
		tunnelType string
		err        error
	}

	komodoTunnelType := "http"
	if *komodoTcpMode {
		komodoTunnelType = "tcp"
	}

	komodoResults := make([]tunnelResult, len(komodoPorts))
	var komodoWg sync.WaitGroup
	for komodoI, komodoP := range komodoPorts {
		komodoWg.Add(1)
		go func(komodoIdx int, komodoPort string) {
			defer komodoWg.Done()
			komodoSub := ""
			if komodoIdx == 0 && komodoTunnelType == "http" {
				komodoSub = komodoSubdomain
			}
			komodoSess, komodoUrl, komodoErr := komodoConnectTunnel(komodoServerAddr, komodoAuthToken, komodoPort, komodoSub, komodoTunnelType)
			komodoResults[komodoIdx] = tunnelResult{port: komodoPort, publicURL: komodoUrl, session: komodoSess, subdomain: komodoSub, tunnelType: komodoTunnelType, err: komodoErr}
		}(komodoI, komodoP)
	}
	komodoWg.Wait()

	fmt.Println()
	komodoAnyOK := false
	if len(komodoPorts) == 1 {
		komodoR := komodoResults[0]
		if komodoR.err != nil {
			fmt.Fprintf(os.Stderr, "  Error: %v\n", komodoR.err)
			os.Exit(1)
		}
		fmt.Println("  Tunnel ready!")
		fmt.Println()
		if komodoR.tunnelType == "tcp" {
			fmt.Printf("  Local   → localhost:%s (TCP)\n", komodoR.port)
		} else {
			fmt.Printf("  Local   → http://localhost:%s\n", komodoR.port)
		}
		fmt.Printf("  Public  → %s\n", komodoR.publicURL)
		komodoAnyOK = true
	} else {
		fmt.Println("  Tunnels ready!")
		fmt.Println()
		for _, komodoR := range komodoResults {
			if komodoR.err != nil {
				fmt.Fprintf(os.Stderr, "  ✗ :%s — %v\n", komodoR.port, komodoR.err)
			} else {
				fmt.Printf("  localhost:%-6s  →  %s\n", komodoR.port, komodoR.publicURL)
				komodoAnyOK = true
			}
		}
	}
	if !komodoAnyOK {
		os.Exit(1)
	}
	fmt.Println()
	fmt.Println("  Press Ctrl+C to stop")
	fmt.Println()

	for _, komodoR := range komodoResults {
		if komodoR.session != nil {
			go komodoRunTunnel(komodoServerAddr, komodoAuthToken, komodoR.port, komodoR.subdomain, komodoR.publicURL, komodoR.tunnelType, komodoR.session)
		}
	}

	komodoQuit := make(chan os.Signal, 1)
	signal.Notify(komodoQuit, syscall.SIGINT, syscall.SIGTERM)
	<-komodoQuit

	fmt.Println("\nTunnel closed.")
}

func komodoApplyClientWizardConfig(komodoCfg *wizard.ClientConfig) {
	komodoValues := map[string]string{
		"KOMODO_SERVER":           komodoCfg.Server,
		"KOMODO_AUTH_TOKEN":       komodoCfg.AuthToken,
		"KOMODO_SUBDOMAIN":        komodoCfg.Subdomain,
		"KOMODO_CONTROL_TLS_MODE": komodoCfg.ControlTLSMode,
		"KOMODO_TLS_SERVER_NAME":  komodoCfg.TLSServerName,
		"KOMODO_TLS_CA_FILE":      komodoCfg.TLSCAFile,
		"KOMODO_INSECURE_MODE":    komodoCfg.InsecureMode,
	}
	for komodoKey, komodoValue := range komodoValues {
		if komodoValue != "" {
			_ = os.Setenv(komodoKey, komodoValue)
		}
	}
}

func komodoConnectTunnel(komodoServerAddr, komodoAuthToken, komodoPort, komodoSubdomain, komodoTunnelType string) (*yamux.Session, string, error) {
	komodoCfg, komodoErr := komodoLoadClientConfig(komodoServerAddr, komodoAuthToken)
	if komodoErr != nil {
		return nil, "", komodoErr
	}
	return komodoConnectTunnelWithConfig(komodoCfg, komodoPort, komodoSubdomain, komodoTunnelType)
}

// komodoConnectTunnelWithConfig bounds TCP retries, TLS and the application
// handshake with one context instead of leaving the OK read unbounded.
func komodoConnectTunnelWithConfig(komodoCfg clientConfig, komodoPort, komodoSubdomain, komodoTunnelType string) (*yamux.Session, string, error) {
	komodoCtx, komodoCancel := context.WithTimeout(context.Background(), komodoCfg.handshakeTimeout)
	defer komodoCancel()
	komodoConn, komodoErr := komodoDialControl(komodoCtx, komodoCfg)
	if komodoErr != nil {
		return nil, "", komodoErr
	}

	komodoCmd := "PORT"
	if komodoTunnelType == "tcp" {
		komodoCmd = "TCP"
	}
	var komodoHandshake string
	switch {
	case komodoCfg.authToken != "" && komodoSubdomain != "" && komodoTunnelType == "http":
		komodoHandshake = fmt.Sprintf("AUTH %s %s %s SUB %s\n", komodoCfg.authToken, komodoCmd, komodoPort, komodoSubdomain)
	case komodoCfg.authToken != "":
		komodoHandshake = fmt.Sprintf("AUTH %s %s %s\n", komodoCfg.authToken, komodoCmd, komodoPort)
	case komodoSubdomain != "" && komodoTunnelType == "http":
		komodoHandshake = fmt.Sprintf("%s %s SUB %s\n", komodoCmd, komodoPort, komodoSubdomain)
	default:
		komodoHandshake = fmt.Sprintf("%s %s\n", komodoCmd, komodoPort)
	}
	if _, komodoErr := io.WriteString(komodoConn, komodoHandshake); komodoErr != nil {
		_ = komodoConn.Close()
		return nil, "", fmt.Errorf("handshake write failed: %w", komodoErr)
	}

	komodoReader := bufio.NewReader(komodoConn)
	komodoLine, komodoErr := komodoReader.ReadString('\n')
	if komodoErr != nil {
		_ = komodoConn.Close()
		return nil, "", fmt.Errorf("handshake failed: %w", komodoErr)
	}
	komodoLine = strings.TrimSpace(komodoLine)
	if !strings.HasPrefix(komodoLine, "OK ") {
		_ = komodoConn.Close()
		return nil, "", komodoHumanServerError(komodoLine)
	}
	komodoFields := strings.Fields(komodoLine)
	if len(komodoFields) < 2 {
		_ = komodoConn.Close()
		return nil, "", fmt.Errorf("invalid server response: %s", komodoLine)
	}
	komodoId := komodoFields[1]
	komodoPublicURL := ""
	if len(komodoFields) >= 3 {
		komodoPublicURL = komodoFields[2]
	}
	_ = komodoConn.SetDeadline(time.Time{})
	komodoYamuxConfig := yamux.DefaultConfig()
	komodoYamuxConfig.StreamOpenTimeout = komodoCfg.handshakeTimeout
	komodoSession, komodoErr := yamux.Client(tunnel.KomodoNewBufConn(komodoConn, komodoReader), komodoYamuxConfig)
	if komodoErr != nil {
		_ = komodoConn.Close()
		return nil, "", fmt.Errorf("yamux failed: %w", komodoErr)
	}
	if komodoPublicURL == "" {
		komodoServerHost, _, _ := net.SplitHostPort(komodoCfg.serverAddr)
		komodoHttpPort := komodoEnvOr("KOMODO_HTTP_PORT", "8080")
		komodoPublicURL = fmt.Sprintf("http://%s.%s:%s", komodoId, komodoServerHost, komodoHttpPort)
	}
	return komodoSession, komodoPublicURL, nil
}

// komodoServeStreams acepta yamux streams y los proxea a la app local en segundo plano.
func komodoServeStreams(komodoSession *yamux.Session, komodoLocalPort string) {
	for {
		komodoStream, komodoErr := komodoSession.Accept()
		if komodoErr != nil {
			return // sesión cerrada (Ctrl+C o error de red)
		}
		go komodoProxyToLocal(komodoStream, komodoLocalPort)
	}
}

// komodoProxyToLocal preserves half-close semantics so a local service can finish
// its response after the peer closes its sending direction.
func komodoProxyToLocal(komodoStream net.Conn, komodoPort string) {
	komodoLocal, komodoErr := net.DialTimeout("tcp", "localhost:"+komodoPort, 5*time.Second)
	if komodoErr != nil {
		fmt.Fprintf(os.Stderr, "\n  No puedo conectar con localhost:%s — ¿se ha cerrado tu programa?\n", komodoPort)
		_ = komodoStream.Close()
		return
	}
	tunnel.KomodoProxy(komodoLocal, komodoStream)
}

// komodoRunTunnel sirve la sesión ya establecida y, si se cae, reconecta
// automáticamente. La sesión inicial NO se vuelve a abrir: se reutiliza la
// que komodoConnectTunnel ya registró en el servidor (evita una segunda conexión
// colgada y que `--sub` falle con "subdomain in use").
func komodoRunTunnel(komodoServerAddr, komodoAuthToken, komodoPort, komodoSubdomain, komodoInitialURL, komodoTunnelType string, komodoSess *yamux.Session) {
	for {
		// Bloquea sirviendo streams hasta que la sesión se cierre.
		komodoServeStreams(komodoSess, komodoPort)
		fmt.Printf("\n  Conexión perdida para :%s. Reconectando en 3 segundos...\n", komodoPort)
		time.Sleep(3 * time.Second)

		// Reconexión: ahora sí abrimos una conexión nueva, porque la
		// anterior ya está cerrada y liberada en el servidor.
		for {
			komodoNewSess, komodoUrl, komodoErr := komodoConnectTunnel(komodoServerAddr, komodoAuthToken, komodoPort, komodoSubdomain, komodoTunnelType)
			if komodoErr != nil {
				fmt.Fprintf(os.Stderr, "\n  Error en túnel :%s — %v\n", komodoPort, komodoErr)
				fmt.Println("  Reintentando en 5 segundos...")
				time.Sleep(5 * time.Second)
				continue
			}
			if komodoUrl != komodoInitialURL {
				fmt.Printf("\n  URL actualizada para :%s → %s\n", komodoPort, komodoUrl)
			}
			komodoSess = komodoNewSess
			break
		}
	}
}

func komodoHumanServerError(komodoLine string) error {
	switch {
	case strings.Contains(komodoLine, "authentication required"):
		return fmt.Errorf("el servidor pide contraseña. Ejecuta 'komodo --setup' para configurar el token")
	case strings.Contains(komodoLine, "invalid token"):
		return fmt.Errorf("la contraseña no coincide con la del servidor. Copia el token exacto de komodo-server")
	case strings.Contains(komodoLine, "invalid handshake"):
		return fmt.Errorf("el servidor no entendió la petición. ¿Tienes la misma versión de komodo y komodo-server?")
	case strings.Contains(komodoLine, "invalid port"):
		return fmt.Errorf("el puerto que pediste no es válido. Usa un número entre 1 y 65535")
	case strings.Contains(komodoLine, "invalid subdomain"):
		return fmt.Errorf("el nombre de subdominio no es válido. Solo letras, números y guiones")
	case strings.Contains(komodoLine, "subdomain in use"):
		return fmt.Errorf("ese nombre de subdominio ya está en uso. Prueba con otro")
	case strings.Contains(komodoLine, "rate limit"):
		return fmt.Errorf("el servidor dice que hay demasiadas conexiones desde tu IP. Espera un poco")
	default:
		return fmt.Errorf("el servidor rechazó la conexión: %s", komodoLine)
	}
}

func komodoPrintClientHelp() {
	fmt.Println(`komodo - Komodo Tunnel · Cliente HTTP y TCP

Uso:
  komodo <puerto>            Abre un túnel para localhost:<puerto>
  komodo <p1> <p2> ...       Múltiples túneles en un solo comando
  komodo --sub <nombre> <p>  URL fija: nombre.tudominio.com
  komodo --tcp <puerto>      Túnel TCP puro (SSH, bases de datos, etc.)
  komodo --setup             Configurar conexión al servidor
  komodo -h                  Mostrar esta ayuda

Ejemplos:
  komodo 3000                Exponer localhost:3000
  komodo 3000 4000 5000      Tres túneles simultáneos
  komodo --sub miapp 3000    URL fija: miapp.tudominio.com
  komodo --tcp 22            Exponer SSH como TCP puro

Variables de entorno:
  KOMODO_SERVER              Dirección del servidor (ej: tudominio.com:7000)
  KOMODO_AUTH_TOKEN          Token obligatorio fuera de loopback explícito
  KOMODO_CONTROL_TLS_MODE    tls (default) o plaintext explícito
  KOMODO_TLS_SERVER_NAME     Nombre para validar el certificado
  KOMODO_TLS_CA_FILE         CA privada adicional en formato PEM
  KOMODO_INSECURE_MODE       loopback o protected; vacío es el modo seguro
  KOMODO_HANDSHAKE_TIMEOUT   Deadline total de conexión y handshake (default: 10s)

La configuración se guarda en client.json, separada de server.json.`)
}

func komodoIsInteractive() bool {
	komodoFi, komodoErr := os.Stdin.Stat()
	if komodoErr != nil {
		return false
	}
	return komodoFi.Mode()&os.ModeCharDevice != 0
}

func komodoEnvOr(komodoKey, komodoFallback string) string {
	if komodoV := os.Getenv(komodoKey); komodoV != "" {
		return komodoV
	}
	return komodoFallback
}
