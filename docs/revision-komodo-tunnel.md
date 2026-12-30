# Revisión técnica de Komodo Tunnel

Revisión local del 30 de diciembre de 2026 sobre el árbol de trabajo de Windows. Incluye los 31 archivos modificados y los 16 nuevos que había antes de esta revisión. Entre los nuevos hay código imprescindible para compilar, como `runtime.go`, `config.go` y `streams.go`. Antes de publicar, comprobar que el conjunto completo compila desde un clon limpio.

## Decisión propuesta

Conservar los dos ejecutables Go, el transporte yamux y el registro en memoria para una sola instancia. El primer objetivo de Komodo Tunnel sería que alguien con servidor y dominio propios pueda publicar una aplicación HTTP o un servicio TCP local, comprobar que funciona y recuperar la conexión tras un corte. Una oferta alojada con cuentas de usuarios exigiría otro diseño.

## Fallos reproducidos con los ejecutables

Compilé `./cmd/komodo` y `./cmd/komodo-server` en una carpeta temporal con perfil independiente. Usé direcciones 127.0.0.1, puertos libres, un token de prueba y desarrollo local con `KOMODO_CONTROL_TLS_MODE=plaintext` y `KOMODO_INSECURE_MODE=loopback`. Los resultados siguientes corresponden a dos ejecuciones locales.

### 1. TCP pierde datos cuando el servicio termina de enviar primero

Con un puerto habilitado en `KOMODO_TCP_PORT_RANGE`, abrir un túnel con `--tcp`. Hacer que el servicio local envíe `hello`, cierre solo la escritura con `CloseWrite` y espere una respuesta. El visitante debe leer hasta EOF y devolver `ack`.

| Trayecto | Recibe el visitante | Recibe el servicio |
|---|---|---|
| TCP directo | hello y EOF | ack |
| TCP por Komodo Tunnel | hello y EOF | EOF sin datos |

En [limits.go](../cmd/komodo-server/limits.go), `limitedConn` envuelve la conexión como `net.Conn` y oculta `CloseWrite`. En [proxy.go](../internal/tunnel/proxy.go), al faltar ese método, el proxy cierra la conexión completa. La prueba existente con sockets directos omite el envoltorio del servidor.

**Corrección prioritaria.** Delegar el cierre de escritura al socket TCP y mantener ocupado el cupo hasta el cierre completo. Probar ambos sentidos con el limitador y yamux activos. Verificar que un segundo visitante recupera el cupo al terminar el primero.

### 2. Prioridad de configuración corregida en KOM-5

El cliente y el servidor usan el primer valor no vacío de cada clave. El orden es entorno del proceso, perfil del rol, `config.json` y `.env`. La [prueba de regresión](../internal/wizard/wizard_test.go) cubre perfiles parciales, conflictos y conservación de los archivos.

### 3. Cierre de la sonda corregido en KOM-6

El cliente abre una conexión TCP adicional por puerto y la cierra sin enviar datos antes de registrar el túnel. La [prueba de regresión](../cmd/komodo/probe_test.go) comprueba que un servicio secuencial recibe EOF y puede atender al visitante.

## Experiencia y estructura

- **Primera ejecución.** El asistente del servidor no configura el rango TCP. La ayuda del cliente ofrece `--tcp`, pero el servidor lo desactiva sin rango y escucha por defecto en loopback. Incorporar una opción explícita para TCP que muestre interfaz, puertos y alcance. Mantenerlo desactivado por defecto.
- **Estado real.** El cliente imprime «Tunnels ready!» incluso si todos los puertos fallaron. Al reconectar compara la URL con la inicial y puede omitir el cambio de B a A tras una secuencia A → B → A. Contar éxitos antes del resumen y recordar la última URL comunicada.
- **Panel.** KOM-12 unifica la [vista previa](../web/dashboard-preview.html) y el panel servido por [dashboard.go](../cmd/komodo-server/dashboard.go). El binario incluye los recursos mediante `go:embed`. Los datos de ejemplo solo se usan al abrir el archivo localmente.

## Identidad y comandos

El cliente se ejecuta con `komodo` y el servidor con `komodo-server`. Los dos usan variables `KOMODO_*`. El panel expone `/_komodo/tunnels` y el control TLS anuncia `komodo/1`. No se mantienen alias. Consulta la [guía de actualización](../README.md#migration-and-compatibility).

## Alcance de las comprobaciones

Pasaron `go test -count=1 -mod=readonly ./...` y `go vet ./...`. Una petición HTTP con Host `demo.localhost` atravesó ambos ejecutables y devolvió el cuerpo esperado `OK`. La suite incluye pruebas de TLS y WebSocket. Quedan por validar un dominio público con ACME, Docker, los archivos distribuidos y el detector de carreras en un entorno con CGO.
