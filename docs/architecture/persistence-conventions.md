# Convenciones de persistencia y `sqlc`

Este documento define las reglas de acceso a datos para el backend de Orbit usando **PostgreSQL + `pgx/v5` + `sqlc`**.

## Estructura

- `db/migrations/` — Esquema fuente de verdad en migraciones SQL versionadas (`goose`).
- `db/queries/` — Consultas SQL explícitas organizadas por módulo/agregado (`*.sql`).
- `sqlc.yaml` — Configuración de generación de código (`pgx/v5`, `uuid`, `time.Time`).
- `internal/persistence/sqlcdb/` — Código Go generado automáticamente por `sqlc`.
- `internal/persistence/` — Pool de conexiones (`db.go`), ejecutor de migraciones (`migrate.go`) y helpers de transacción (`tx.go`).

> **Regla estricta:** **no editar manualmente** ningún archivo dentro de `internal/persistence/sqlcdb/`. Todo cambio de esquema o consulta debe hacerse en `db/migrations/` o `db/queries/` y regenerarse con `sqlc`.

## Comandos de generación y verificación

```bash
# Regenerar código Go desde db/migrations/ y db/queries/
make sqlc-generate

# Verificar en CI o local que no hay drift entre SQL y código generado
make sqlc-verify
```

En CI, la generación debe ser reproducible: cualquier diferencia sin regenerar en `internal/persistence/sqlcdb/` falla el pipeline.

## Convenciones para escribir consultas SQL

1. **Un archivo por dominio:** agrupar consultas en `db/queries/<modulo>.sql` (por ejemplo `users.sql`, `projects.sql`, `tasks.sql`).
2. **Nomenclatura explícita:** usar `-- name: <Verbo><Entidad>[<Detalle>] :<tipo>` (`:one`, `:many`, `:exec`, `:execrows`). Ejemplo: `GetProjectByID`, `ListTasksByProject`.
3. **Columnas explícitas:** evitar `SELECT *` en consultas de dominio; listar las columnas necesarias para mantener contratos estables y minimizar transferencia.
4. **Aislamiento multi-tenant obligatorio:** toda consulta sobre recursos de negocio debe recibir `organization_id` y filtrar explícitamente por él (`WHERE organization_id = $1 AND id = $2`). No resolver recursos solo por `id`.
5. **Borrado lógico:** las consultas activas deben filtrar `archived_at IS NULL` / `deleted_at IS NULL` salvo que la operación solicite explícitamente recursos archivados.
6. **Sin repository genérico:** cada servicio de dominio consume `*sqlcdb.Queries` (o la interfaz `sqlcdb.Querier`) directamente o mediante métodos pequeños y explícitos cerca del dominio, sin capas CRUD genéricas.
7. **Límites y paginación:** las consultas de listado deben incluir `LIMIT` / `OFFSET` o paginación por cursor; nunca devolver listas sin cota.
8. **Consultas dinámicas:** cuando una pantalla requiera filtros opcionales combinados, usar parámetros tipados (`sqlc.narg`) con cuidado de los planes SQL, o SQL parametrizado explícito con `pgx` si el plan dinámico lo exige.

## Transacciones explícitas

- Toda operación que modifique múltiples tablas o inserte un evento en `outbox_events` debe ejecutarse dentro de una transacción usando `persistence.WithTx` o `persistence.WithTxQueries`.
- Nunca mantener una transacción abierta durante llamadas HTTP externas o envío de correo.
- Pasar siempre `context.Context` con timeout razonable como primer argumento.
