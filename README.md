# Bloc de notas (notepad-go)

Clon del Bloc de notas de Windows 11 escrito en **Go** con la interfaz
**nativa de MyGo** (`github.com/egoist/mygo/ui`). No usa HTML, JavaScript,
WebView ni ningún framework web: la ventana, los controles y el editor se
dibujan con el toolkit nativo de MyGo.

## Capturas de pantalla

Las capturas muestran el mismo documento Markdown en vista dividida, con el
editor y la vista previa nativa abiertos a la vez.

### Tema claro

![Bloc de notas en tema claro con un documento Markdown de ejemplo](screenshots/notepad-light.png)

### Tema oscuro

![Bloc de notas en tema oscuro con un documento Markdown de ejemplo](screenshots/notepad-dark.png)

## Funcionalidades

- **Barra de título estilo Windows 11 Notepad**: icono de la aplicación
  independiente a la izquierda, pestañas integradas con la activa pegada a la
  barra de herramientas, esquinas superiores redondeadas, indicador gris de
  cambios, botón `+` y controles nativos de ventana. El botón de cerrar de cada
  pestaña aparece al pasar el ratón.
- **Interfaz tipo editor moderno**: barra de herramientas con menús `Archivo`,
  `Editar` y `Ver`, y barra de estado con posición, palabras, autoguardado,
  codificación, modo y zoom.
- **Tema claro y oscuro** con opción **Sistema** por defecto, sincronizada con
  el tema del sistema operativo. Se puede cambiar desde `Ver > Tema`.
- **Pestañas**: crear, cerrar (con confirmación si hay cambios), cambiar y
  reordenar arrastrando. La pestaña activa muestra su icono y un punto azul
  cuando es nueva o tiene cambios sin guardar en el archivo.
- **Fuente de 14 px** en el editor, ajustable desde `Ver`, con `Ctrl++`,
  `Ctrl+-` y `Ctrl+0` (Cmd en macOS). El porcentaje de zoom se muestra en la
  barra de estado y el tamaño se conserva entre sesiones.
- **Archivos `.txt` y `.md`**: diálogos nativos de abrir y guardar (con
  múltiples archivos al abrir), asociaciones de archivo en los paquetes y
  apertura desde el sistema o la línea de comandos.
- **Modos Texto sin formato y Markdown** en la barra de herramientas. Los
  documentos Markdown se abren en **vista dividida** (editor a la izquierda y
  vista previa a la derecha) y se puede cambiar a **Solo editor** o **Solo
  vista previa** con los botones de iconos. El HTML crudo se muestra como
  texto y no se cargan imágenes ni recursos remotos automáticamente.
- **Autoguardado de sesión**: los borradores, el orden de las pestañas, la
  pestaña activa y las preferencias se escriben de forma atómica en
  `session.json` poco después de cada cambio y al cerrar la aplicación. Si la
  aplicación se cierra, al volver se recuperan incluso las pestañas sin
  guardar.
- **Protección frente a conflictos**: el autoguardado nunca escribe en los
  archivos originales; solo lo hacen `Guardar` y `Guardar como`. Si otro
  programa modifica un archivo con cambios pendientes, se conserva el borrador
  y se pregunta antes de sobrescribir. Un archivo sin borradores pendientes
  adopta el contenido actualizado al reiniciar.
- **Icono** generado a partir de `logo.png` (`resources/icon.png`), usado en la
  ventana (`Window.SetIcon`) y en los paquetes de Windows, macOS y Linux.
- **Instancia única**: abrir otro archivo con la aplicación en marcha la trae
  al frente y abre el archivo en una pestaña.

## Estructura

| Ruta | Responsabilidad |
|---|---|
| `main.go` | Arranque, menú nativo, icono, asociaciones de archivo e instancia única. |
| `app.go`, `view.go`, `icons.go` | Estado de la interfaz, vistas nativas (título con pestañas, barra de herramientas, editor, vista previa dividida, estado y diálogos) e iconos SVG. |
| `internal/appearance` | Preferencias de tema y tamaño de fuente, límites y temas de MyGo. |
| `internal/documents` | Formatos `.txt`/`.md`, escritura atómica y huellas SHA-256. |
| `internal/notepad` | Modelo del espacio de trabajo: pestañas, borradores, conflictos y restauración. |
| `internal/session` | Persistencia versionada de `session.json`. |
| `internal/markdown` | Opciones seguras y vista previa nativa de Markdown. |
| `scripts/icongen.go` | Genera `resources/icon.png` y los iconos de Flatpak desde `logo.png`. |
| `packaging/flatpak` | Manifiesto, `.desktop`, metainformación AppStream e iconos. |
| `.github/workflows` | Pipelines manuales para Windows, macOS y Linux (Flatpak). |

La sesión se guarda en el directorio de datos de usuario de MyGo
(`%AppData%\Bloc de notas` en Windows, `~/Library/Application Support/Bloc de
notas` en macOS, `~/.config/Bloc de notas` o el directorio XDG de la app en
Linux; dentro del sandbox Flatpak queda en el directorio persistente de la
aplicación).

## Requisitos

- Go **1.27.3** o posterior (lo exige MyGo).
- Para ejecutar en Linux: GTK 4.14 o posterior (sin WebKitGTK: la app se
  compila con la etiqueta `mygo_nowwebview`).
- Para empaquetar: el CLI de MyGo está fijado como `tool` en `go.mod`, no hace
  falta instalar Bun ni Node.

## Desarrollo y pruebas

```sh
go run .                     # ejecuta la aplicación nativa
go tool mygo dev             # desarrollo con recarga en vivo
go tool mygo vet .           # comprobaciones del modelo de UI de MyGo
go test ./...                # pruebas de lógica y de interfaz sin ventana
```

Las pruebas de interfaz usan `ui.NewTester` de MyGo: montan la vista real sin
ventana y simulan clics, escritura, teclado y tiempo virtual.

## Compilar localmente

```sh
# Windows (ejecutable + instalador NSIS)
go tool mygo build -platform windows/amd64

# macOS (.app + .dmg; en macOS)
go tool mygo build -platform darwin/universal

# Linux (binario y archivos de escritorio; la entrega final es Flatpak)
go tool mygo build -platform linux/amd64
```

Con `GOFLAGS=-tags=mygo_nowwebview` los binarios excluyen el motor web, que no
se usa. Los pipelines ya lo aplican.

## Pipelines manuales

Los tres workflows se lanzan a mano desde **Actions > Run workflow**:

- **Windows (manual)** (`.github/workflows/windows.yml`): elige `amd64` o
  `arm64`; ejecuta pruebas y vet, compila con `go tool mygo build` y publica
  como artefacto el ejecutable y el instalador de `build/windows-<arch>/`.
- **macOS (manual)** (`.github/workflows/macos.yml`): elige `universal`,
  `arm64` o `amd64`; compila la app y el `.dmg` en `build/darwin-<arch>/` y los
  publica como artefacto. La firma es ad hoc salvo que configures una identidad
  Developer ID y notarización en `mygo.json` y secretos del repositorio.
- **Linux Flatpak (manual)** (`.github/workflows/linux-flatpak.yml`): ejecuta
  pruebas y vet, instala el runtime y SDK de GNOME 48, compila el binario de
  Linux con MyGo, monta las fuentes en `packaging/flatpak/files/`, construye el
  paquete con `flatpak-builder` y publica `notepad-go-linux-amd64.flatpak`.
  También instala el bundle y verifica sus metadatos.

Los borradores de la sesión y la configuración no salen del directorio de
datos de la app, por lo que los workflows no necesitan secretos adicionales.

## Flatpak local

El manifiesto está en `packaging/flatpak/dev.notepadgo.Notepad.yml` y usa
`org.gnome.Platform//48` / `org.gnome.Sdk//48` (GTK 4.14+). Para construirlo
manualmente en Linux:

```sh
GOFLAGS=-tags=mygo_nowwebview go tool mygo build -platform linux/amd64

mkdir -p packaging/flatpak/files
cp build/linux-amd64/notepad-go packaging/flatpak/files/
cp packaging/flatpak/dev.notepadgo.Notepad.desktop packaging/flatpak/files/
cp packaging/flatpak/dev.notepadgo.Notepad.metainfo.xml packaging/flatpak/files/
cp packaging/flatpak/notepad-go-256.png packaging/flatpak/files/
cp packaging/flatpak/notepad-go-512.png packaging/flatpak/files/
cp resources/icon.png packaging/flatpak/files/icon.png

flatpak-builder --user --disable-rofiles-fuse --force-clean \
  --repo=packaging/flatpak/repo packaging/flatpak/build-dir \
  packaging/flatpak/dev.notepadgo.Notepad.yml
flatpak build-bundle packaging/flatpak/repo notepad-go-linux-amd64.flatpak dev.notepadgo.Notepad
flatpak install --user -y ./notepad-go-linux-amd64.flatpak
flatpak run dev.notepadgo.Notepad
```

El sandbox solo recibe Wayland/X11, IPC y DRM; los archivos se abren y guardan
mediante los diálogos del portal del escritorio.

## Regenerar los iconos

```sh
go run scripts/icongen.go
```

El script recorta y centra `logo.png` en un icono cuadrado de 1024×1024 para
MyGo y genera las variantes de 512 y 256 px que usa Flatpak.
