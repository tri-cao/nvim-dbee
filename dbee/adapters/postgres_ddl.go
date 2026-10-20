package adapters

import "github.com/kndndrj/nvim-dbee/dbee/core"

var _ core.DDLMetadataDriver = (*postgresDriver)(nil)

// MetadataDDL skips bulk DDL collection: Postgres has no SHOW CREATE, so DDL is
// rebuilt from the catalog per object, which is too slow to run for every table
// up front. The handler reads it on demand when a table is previewed.
func (c *postgresDriver) MetadataDDL([]*core.Structure) (map[string]string, error) {
	return map[string]string{}, nil
}

// postgresDDLQuery rebuilds CREATE TABLE / CREATE [MATERIALIZED] VIEW from the
// catalog, since Postgres has no SHOW CREATE equivalent.
func postgresDDLQuery(opts *core.TableOptions) string {
	return `
SELECT
  CASE
    WHEN rel.relkind IN ('v', 'm') THEN
      'CREATE ' || CASE WHEN rel.relkind = 'm' THEN 'MATERIALIZED ' ELSE '' END || 'VIEW ' || rel.qname || ' AS' || E'\n' || pg_get_viewdef(rel.oid, true)
    ELSE
      'CREATE TABLE ' || rel.qname || E' (\n' || concat_ws(E',\n',
        (SELECT string_agg(
            '    ' || quote_ident(a.attname) || ' ' || format_type(a.atttypid, a.atttypmod)
            || CASE WHEN a.attnotnull THEN ' NOT NULL' ELSE '' END
            || CASE
                 WHEN d.adbin IS NULL THEN ''
                 WHEN a.attgenerated = 's' THEN ' GENERATED ALWAYS AS (' || pg_get_expr(d.adbin, d.adrelid) || ') STORED'
                 ELSE ' DEFAULT ' || pg_get_expr(d.adbin, d.adrelid)
               END,
            E',\n' ORDER BY a.attnum)
         FROM pg_attribute a
         LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
         WHERE a.attrelid = rel.oid AND a.attnum > 0 AND NOT a.attisdropped),
        (SELECT string_agg('    CONSTRAINT ' || quote_ident(k.conname) || ' ' || pg_get_constraintdef(k.oid, true), E',\n'
            ORDER BY CASE k.contype WHEN 'p' THEN 0 WHEN 'u' THEN 1 WHEN 'c' THEN 2 ELSE 3 END, k.conname)
         FROM pg_constraint k
         WHERE k.conrelid = rel.oid AND k.contype IN ('p', 'u', 'f', 'c', 'x'))
      ) || E'\n);'
  END
  || coalesce(E'\n\n' || (
       SELECT string_agg(i.indexdef || ';', E'\n' ORDER BY i.indexname)
       FROM pg_indexes i
       WHERE i.schemaname = rel.nspname AND i.tablename = rel.relname
         AND i.indexname NOT IN (SELECT k.conname FROM pg_constraint k WHERE k.conrelid = rel.oid)
     ), '') AS ddl
FROM (
  SELECT c.oid, c.relkind, c.relname, n.nspname,
         quote_ident(n.nspname) || '.' || quote_ident(c.relname) AS qname
  FROM pg_class c
  JOIN pg_namespace n ON n.oid = c.relnamespace
  WHERE n.nspname = ` + ddlLiteral(opts.Schema) + ` AND c.relname = ` + ddlLiteral(opts.Table) + `
) rel`
}
