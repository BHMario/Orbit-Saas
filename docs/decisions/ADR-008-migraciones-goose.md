# ADR-008: Herramienta de migraciones SQL (goose)

## Estado
Aceptada

## Fecha
2026-12-02

## Contexto
Orbit utiliza PostgreSQL con migraciones SQL explícitas y versionadas (`db/migrations/`). Necesitamos una herramienta de migraciones que:
- Mantenga SQL puro y versionado en archivos numerados.
- Funcione de forma reproducible en local, CI y producción sin depender de binarios externos difíciles de fijar entre sistemas operativos.
- Pueda ejecutarse tanto desde línea de comandos (`make migrate-up/down/status`) como programáticamente en pruebas de integración.

## Decisión
Adoptamos **`pressly/goose/v3`** integrado como librería Go junto con un binario interno `cmd/migrate` y `embed.FS` en `db/migrations/embed.go`:

- Las migraciones se escriben en SQL estándar en `db/migrations/` con formato secuencial (`00001_nombre.sql`) y directivas `-- +goose Up` / `-- +goose Down`.
- `internal/persistence` expone el ejecutor de migraciones usando `goose.NewProvider` sobre `pgx/v5/stdlib`.
- `cmd/migrate` provee los subcomandos `up`, `down`, `status` y `version`, invocados desde el `Makefile`.
- Los archivos `.sql` quedan embebidos mediante `embed.FS` para evitar dependencias de rutas relativas en tests o contenedores.

## Consecuencias

### Positivas
- No requiere instalar binarios externos (`goose` o `golang-migrate`) en máquinas de desarrollo ni en CI.
- Misma versión exacta de la herramienta fijada en `go.mod` / `go.sum`.
- Permite ejecutar migraciones desde DB vacía directamente dentro de los tests de integración.
- Compatible con `pgx/v5` sin drivers SQL duplicados.

### Negativas
- Añade `github.com/pressly/goose/v3` como dependencia directa en `go.mod`.
- Cada migración requiere definir explícitamente `-- +goose Up` y `-- +goose Down`.

## Alternativas consideradas
- **`golang-migrate` CLI externa:** requiere instalar y fijar un binario externo en cada entorno (Windows, Linux, CI).
- **`goose` CLI externa:** misma fricción de distribución que `golang-migrate`, aunque el formato de archivos SQL es idéntico.
- **Runner propio sin librería:** innecesario y propenso a errores sutiles (locks, registro de versiones, parsing de bloques SQL).
