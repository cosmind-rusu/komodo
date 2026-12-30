# Contribuir a Komodo Tunnel

Gracias por tu interés en contribuir. Antes de mandar un PR grande, abre un issue para discutir el problema y el enfoque.

## Requisitos y setup

Necesitas Go 1.26.3 o una versión posterior, igual que indica `go.mod`. El module path canónico es `github.com/cosmind-rusu/komodo`; CI y release toman la versión de Go de ese archivo.

Desde la raíz del proyecto, ejecuta

```bash
go build -mod=readonly ./...
go vet -mod=readonly ./...
go test -mod=readonly ./...
```

Una compilación local sin las variables de versión de GoReleaser muestra `komodo dev` o `komodo-server dev` al usar `-v`. Es lo esperado.

## Nombres del proyecto

- Usa **Komodo Tunnel** en textos y `komodo` y `komodo-server` en la terminal.
- Usa `KOMODO_*` para las variables de entorno y `komodo` para las funciones y variables internas. En Go exporta con `Komodo` y nombra las pruebas `TestKomodo…`.
- Mantén los nombres exigidos por Go y sus interfaces, incluidos `main`, `ServeHTTP`, `RoundTrip` y `Close`. Los campos JSON mantienen el contrato del panel.
- Para cambiar metadatos de compilación usa `main.komodoVersion`, `main.komodoCommit` y `main.komodoDate`.

## Flujo de trabajo

1. Haz fork del repositorio y crea una rama a partir de `main`.
2. Haz cambios acotados y añade o actualiza tests para el comportamiento modificado.
3. Ejecuta `go fmt ./...`, `go vet -mod=readonly ./...`, `go test -mod=readonly ./...` y `go build -mod=readonly ./...`.
4. Si cambias configuración, protocolo, comandos, seguridad o limitaciones visibles, actualiza también el README y las páginas de `docs/wiki` afectadas.
5. Abre el pull request describiendo el problema, el cambio y las pruebas ejecutadas. Indica cualquier caso que no hayas podido probar.

No cambies el module path ni actualices manifests como efecto lateral de los tests. Los comandos con `-mod=readonly` ayudan a detectar ese problema.

## Pruebas de comportamiento

El repositorio incluye tests unitarios y de integración en los paquetes Go. Los cambios de seguridad y ciclo de vida deben conservar o ampliar cobertura para:

- TLS antes del handshake y de yamux, verificación de CA y SAN, ALPN y rechazo de certificados no confiables;
- token ausente o incorrecto, binds loopback y públicos, y políticas `loopback` y `protected`;
- HostPolicy de ACME, nombres desconocidos o anidados y redirects con Host hostil;
- saturación, rechazo y liberación de conexiones y streams, con presupuestos global y por túnel, reversión al fallar la apertura y half-close antes del cierre completo;
- CONNECT sobre HTTP/2 y writers sin Hijacker, hijacks o escrituras fallidas, comprobando que ambos presupuestos de streams quedan libres para peticiones posteriores;
- autenticación Basic y Bearer del dashboard, métodos no permitidos, ausencia de CORS permisivo y metadatos retirados;
- deadlines de handshake, half-close TCP, listener listo antes de `OK` y apagado acotado;
- precedencia de `server.json`, `client.json`, `config.json` legacy y `.env`, sin sobrescribir el archivo legacy.

Las pruebas TLS crean certificados autofirmados efímeros con `crypto/x509`. No uses certificados, claves o tokens reales en tests. No contactes con Let's Encrypt ni con otro ACME para probar nombres hostiles: la validación de HostPolicy debe ser local.

También hay dos comprobaciones manuales con servicios locales:

```bash
go run ./cmd/komodo-test-tcp
go run ./cmd/komodo-test-websocket
```

Ejecuta la que corresponda cuando cambies el reenvío TCP, los upgrades HTTP o el ciclo de vida de las sesiones. No uses túneles públicos ni datos reales para estas pruebas.

Cuando el entorno tenga CGO y un compilador C, ejecuta también:

```bash
go test -mod=readonly -race ./...
```

En la validación local reciente no se pudo ejecutar `-race` porque el entorno Windows no tenía gcc. CI en Linux también declara `go test -race -mod=readonly ./...` con `CGO_ENABLED=1`, pero ese trabajo de GitHub no se ejecutó ni se observó su resultado durante este cambio. No afirmes que pasó hasta disponer de un resultado real. Los tests funcionales de límites tampoco son benchmarks ni pruebas de carga.

## Estilo de código

- Usa el formato estándar de Go con `go fmt`.
- Los comentarios y mensajes de commit pueden ir en español o inglés; mantén un criterio consistente dentro de cada cambio.
- Evita añadir dependencias salvo que resuelvan una necesidad concreta que la biblioteca estándar y las dependencias actuales no cubran.
- No afirmes compatibilidad, rendimiento o seguridad sin una prueba reproducible o evidencia revisable.
- No introduzcas fallback a plaintext, omisión de verificación TLS o autenticación opcional fuera de las políticas explícitas existentes sin discutir antes el impacto de seguridad y migración.

## Documentación

Los materiales públicos deben reflejar el código, no una hoja de ruta. Al documentar una función, incluye sus valores predeterminados, requisitos de red, migración y límites cuando sean relevantes. No uses cifras de usuarios o rendimiento, testimonios ni garantías sin una fuente verificable.

Distingue siempre estos planos:

- TLS y verificación entre `komodo` y `komodo-server`;
- HTTPS entre visitantes HTTP y el servidor;
- protección propia del protocolo expuesto por un túnel TCP;
- conexión local del cliente a `localhost`;
- autenticación de registro y dashboard frente a autenticación de visitantes.

No presentes los límites de conexiones o streams como límites de memoria, CPU, ancho de banda, goroutines o bytes. No afirmes validación de Docker, ACME real, `-race` sin ejecutarla. La existencia de archivos de despliegue solo demuestra configuración declarativa.

Para cambios de documentación, revisa los enlaces internos, las variables y los ejemplos contra el código, y ejecuta `git diff --check`. No hace falta añadir una herramienta nueva solo para validar Markdown.

## Reportar bugs

Abre un issue con:

- pasos para reproducir el problema;
- comportamiento esperado y observado;
- versión o commit de komodo, sistema operativo y arquitectura;
- configuración relevante y registros, con tokens, claves privadas, dominios privados, IP y otros datos sensibles eliminados.

Si el problema requiere una topología concreta, indica si usas binarios, Docker, un proxy inverso o una plataforma alojada, y qué puertos, certificados y nombres DNS llegan realmente a `komodo-server`. No adjuntes archivos `.env`, JSON de configuración o material TLS sin retirar antes todos los secretos.
