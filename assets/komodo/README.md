# Komodo Tunnel

[Vista previa](identidad.png) · [Presentación adaptativa](identidad.html)

El cuerpo del varano se cierra alrededor de un túnel en espiral. La sonrisa, las manchas redondas y la pata distinguen al animal en la versión principal. La versión pequeña conserva el perfil y la cola.

| Uso | Archivo | Tamaño mínimo recomendado |
| --- | --- | --- |
| Símbolo en fondo claro | komodo.svg | 36 px |
| Símbolo en fondo oscuro | mint.svg | 36 px |
| Firma horizontal | horizontal-komodo.svg o horizontal-mint.svg | 200 px de ancho |
| Firma vertical | stacked-komodo.svg o stacked-mint.svg | 150 px de ancho |
| Símbolo reducido | small.svg | 16 px |
| Navegador | favicon.svg, favicon.ico y PNG | 16, 32 y 48 px |
| Aplicación | app.svg y PNG | 180, 192 y 512 px |

Usa las variantes black y white para impresión a una tinta. En los SVG de firma, el nombre está trazado a partir de Arial Bold. No necesitan fuentes instaladas. Para la interfaz se usa Rubik, con Bowlby One SC para los titulares y para la terminal Consolas o Liberation Mono.

## Color

| Nombre | HEX | RGB | CMYK aproximado |
| --- | --- | --- | --- |
| Verde | #009963 | 0 153 99 | 100 0 35 40 |
| Menta | #69F6AE | 105 246 174 | 57 0 29 4 |
| Manglar | #082F25 | 8 47 37 | 83 0 21 82 |
| Bosque | #103F33 | 16 63 51 | 75 0 19 75 |
| Marfil | #FFF8F1 | 255 248 241 | 0 3 5 0 |

Combina verde con marfil y menta con verde manglar. Reserva alrededor del logo un cuarto de la altura del símbolo. Mantén la proporción, la dirección del hocico y los huecos de la silueta. Evita contornos, efectos de sombra y fondos con detalle detrás del ojo. Comprueba los colores con imprenta antes de producir material físico.

## Integración web

Copia los recursos de iconos y el manifiesto juntos al directorio público. Adapta las rutas al alojamiento.

```html
<link rel="icon" type="image/svg+xml" href="favicon.svg">
<link rel="icon" sizes="32x32" href="favicon-32.png">
<link rel="apple-touch-icon" href="app-180.png">
<link rel="manifest" href="site.webmanifest">
```

La landing usa copias de mint.svg y favicon.svg en web para funcionar de forma autónoma. El logo de la raíz corresponde a komodo.svg.
