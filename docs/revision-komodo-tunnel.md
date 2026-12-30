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

### 2. El asistente puede guardar una configuración que se ignora al reiniciar

En un perfil vacío, guardar un destino válido en `komodo/client.json`, otro inválido en `komodo/config.json` y un tercero con puerto cero en el `.env` situado junto al ejecutable. Dejar `KOMODO_SERVER` fuera del entorno del proceso. Con una aplicación local activa, el cliente rechazó el puerto cero. Al quitar el archivo de entorno rechazó el destino antiguo. Solo al retirar ambos conectó al destino del asistente.

[komodoLoadRoleEnv](../internal/wizard/wizard.go) carga el entorno, el archivo local y el perfil heredado antes que el perfil del rol. El [README](../README.md#configuration-loading-order) describe el comportamiento actual. Afecta también al servidor. Puede mezclar destino y token de archivos distintos.

**Corrección prioritaria.** Aplicar por clave el orden propuesto de mayor a menor prioridad. Primero el entorno del proceso, después el JSON del rol, luego el JSON heredado y al final `.env`. Cubrir ambos roles, valores parciales y conflictos. Mostrar el origen de cada ajuste en un diagnóstico que oculte los secretos.

### 3. La comprobación de puertos deja una conexión abierta

En [el cliente](../cmd/komodo/main.go), el primer `net.DialTimeout` descarta la conexión válida sin cerrarla. El servicio de prueba aceptó esa conexión antes del primer visitante y seguía esperando datos tras 400 ms. Un servicio que atiende una sola conexión a la vez puede quedar bloqueado.

**Corrección.** Cerrar cada sonda inmediatamente y verificar que el servicio recibe EOF antes de atender tráfico. Documentar que la comprobación genera una conexión extra.

## Experiencia y estructura

- **Primera ejecución.** El asistente del servidor no configura el rango TCP. La ayuda del cliente ofrece `--tcp`, pero el servidor lo desactiva sin rango y escucha por defecto en loopback. Incorporar una opción explícita para TCP que muestre interfaz, puertos y alcance. Mantenerlo desactivado por defecto.
- **Estado real.** El cliente imprime «Tunnels ready!» incluso si todos los puertos fallaron. Al reconectar compara la URL con la inicial y puede omitir el cambio de B a A tras una secuencia A → B → A. Contar éxitos antes del resumen y recordar la última URL comunicada.
- **Panel.** [main.go](../cmd/komodo-server/main.go) reúne CLI, límites, negociación, proxy y una página HTML completa. [La vista previa](../web/dashboard-preview.html) es otra copia. Extraer el HTML a un recurso con `go:embed` y usar el mismo fichero con datos de ejemplo para la vista previa. Separar negociación y proxy en archivos del mismo paquete antes de plantear nuevos servicios.

## Identidad y comandos

El cliente se ejecuta con `komodo` y el servidor con `komodo-server`. Los dos usan variables `KOMODO_*`. El panel expone `/_komodo/tunnels` y el control TLS anuncia `komodo/1`. No se mantienen alias. Consulta la [guía de actualización](../README.md#migration-and-compatibility).

## Alcance de las comprobaciones

Pasaron `go test -count=1 -mod=readonly ./...` y `go vet ./...`. Una petición HTTP con Host `demo.localhost` atravesó ambos ejecutables y devolvió el cuerpo esperado `OK`. La suite incluye pruebas de TLS y WebSocket. Quedan por validar un dominio público con ACME, Docker, los archivos distribuidos y el detector de carreras en un entorno con CGO.
