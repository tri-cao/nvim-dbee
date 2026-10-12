package adapters

import (
	"context"
	"fmt"

	"github.com/kndndrj/nvim-dbee/dbee/core"
)

var _ core.MetadataDriver = (*mySQLDriver)(nil)

// Metadata reads every column with one information_schema query instead of a
// DESCRIBE per table, which takes minutes on servers with thousands of tables.
func (c *mySQLDriver) Metadata() (*core.Metadata, error) {
	structure, err := c.Structure()
	if err != nil {
		return nil, err
	}

	rows, err := c.Query(context.TODO(), "SELECT table_schema, table_name, column_name, column_type FROM information_schema.columns ORDER BY table_schema, table_name, ordinal_position")
	if err != nil {
		return nil, fmt.Errorf("information_schema.columns: %w", err)
	}
	defer rows.Close()

	columns := make(map[string][]*core.Column)
	for rows.HasNext() {
		row, err := rows.Next()
		if err != nil {
			return nil, err
		}
		if len(row) < 4 {
			return nil, fmt.Errorf("information_schema.columns: expected 4 fields, got %d", len(row))
		}
		var fields [4]string
		for i := range fields {
			switch v := row[i].(type) {
			case string:
				fields[i] = v
			case []byte:
				fields[i] = string(v)
			default:
				return nil, fmt.Errorf("information_schema.columns: unexpected %T in field %d", v, i)
			}
		}
		key := core.ColumnKey(&core.TableOptions{Schema: fields[0], Table: fields[1], Materialization: core.StructureTypeTable})
		columns[key] = append(columns[key], &core.Column{Name: fields[2], Type: fields[3]})
	}

	// DDL needs one SHOW CREATE per table, which takes minutes on servers with
	// thousands of tables. An empty non-nil map skips bulk collection; the
	// handler reads DDL on demand when a table is previewed.
	return &core.Metadata{Structure: structure, Columns: columns, DDL: map[string]string{}}, nil
}
