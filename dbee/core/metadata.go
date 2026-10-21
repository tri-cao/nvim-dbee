package core

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// ddlQueryTimeout bounds one DDL lookup, so an unreachable database fails fast
// instead of waiting for the OS TCP connect timeout.
var ddlQueryTimeout = 15 * time.Second

// Metadata is a snapshot of database structure, columns, and available DDL.
type Metadata struct {
	Structure []*Structure
	Columns   map[string][]*Column
	DDL       map[string]string
}

// MetadataDriver can collect schemas more efficiently than individual Columns calls.
type MetadataDriver interface {
	Metadata() (*Metadata, error)
}

// DDLMetadataDriver can fetch DDL in batches rather than querying each table.
type DDLMetadataDriver interface {
	MetadataDDL(structure []*Structure) (map[string]string, error)
}

// ColumnKey keeps tables with the same name in different schemas distinct.
func ColumnKey(opts *TableOptions) string {
	key, _ := json.Marshal([3]string{opts.Schema, opts.Table, opts.Materialization.String()})
	return string(key)
}

// MetadataCacheKey identifies the actual connection without storing its credentials.
func (c *Connection) MetadataCacheKey() string {
	key, _ := json.Marshal([3]string{c.params.Type, c.params.URL, c.metadataDatabase})
	return fmt.Sprintf("%x", sha256.Sum256(key))
}

func (c *Connection) GetMetadata() (*Metadata, error) {
	var metadata *Metadata
	var err error
	if driver, ok := c.driver.(MetadataDriver); ok {
		metadata, err = driver.Metadata()
	} else {
		metadata, err = c.collectColumns()
	}
	if err != nil {
		return nil, err
	}
	if metadata == nil || metadata.Columns == nil {
		return nil, fmt.Errorf("incomplete metadata snapshot")
	}
	return c.collectDDL(metadata)
}

func (c *Connection) collectDDL(metadata *Metadata) (*Metadata, error) {
	var err error
	if metadata.DDL != nil {
		return metadata, nil
	}
	if driver, ok := c.driver.(DDLMetadataDriver); ok {
		metadata.DDL, err = driver.MetadataDDL(metadata.Structure)
		if err != nil {
			return nil, err
		}
		return metadata, nil
	}
	metadata.DDL, err = c.collectDDLParallel(metadata.Structure)
	if err != nil {
		return nil, err
	}
	return metadata, nil
}

// ddlWorkers bounds concurrent DDL queries so large schemas don't take one
// round trip per table in sequence, nor exhaust the server's connections.
const ddlWorkers = 8

type ddlJob struct {
	opts  *TableOptions
	query string
}

// collectDDLParallel fetches DDL for every table. Tables whose DDL cannot be read
// (e.g. a broken view or missing privilege) are skipped; the snapshot is only
// rejected when no DDL could be read at all.
func (c *Connection) collectDDLParallel(structure []*Structure) (map[string]string, error) {
	var jobs []ddlJob
	var collect func([]*Structure)
	collect = func(nodes []*Structure) {
		for _, node := range nodes {
			if node.Type != StructureTypeNone && node.Type != StructureTypeSchema && c.adapter != nil {
				opts := &TableOptions{Schema: node.Schema, Table: node.Name, Materialization: node.Type}
				if query := c.GetHelpers(opts)["DDL"]; strings.TrimSpace(query) != "" {
					jobs = append(jobs, ddlJob{opts: opts, query: query})
				}
			}
			collect(node.Children)
		}
	}
	collect(structure)

	results := make([]string, len(jobs))
	errs := make([]error, len(jobs))
	queue := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < ddlWorkers && w < len(jobs); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				results[i], errs[i] = c.queryDDL(jobs[i].query)
			}
		}()
	}
	for i := range jobs {
		queue <- i
	}
	close(queue)
	wg.Wait()

	ddls := make(map[string]string, len(jobs))
	var firstErr error
	for i, job := range jobs {
		if errs[i] != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("DDL for %s.%s: %w", job.opts.Schema, job.opts.Table, errs[i])
			}
			continue
		}
		ddls[ColumnKey(job.opts)] = results[i]
	}
	if len(jobs) > 0 && len(ddls) == 0 {
		return nil, firstErr
	}
	return ddls, nil
}

func (c *Connection) collectColumns() (*Metadata, error) {
	structure, err := c.GetStructure()
	if err != nil {
		return nil, err
	}
	return c.columnsForStructure(structure)
}

func (c *Connection) columnsForStructure(structure []*Structure) (*Metadata, error) {
	metadata := &Metadata{Structure: structure, Columns: make(map[string][]*Column)}
	var collect func([]*Structure) error
	collect = func(nodes []*Structure) error {
		for _, node := range nodes {
			if node.Type != StructureTypeNone && node.Type != StructureTypeSchema && len(node.Children) == 0 {
				opts := &TableOptions{Schema: node.Schema, Table: node.Name, Materialization: node.Type}
				columns, err := c.GetColumns(opts)
				if err != nil {
					return fmt.Errorf("columns for %s.%s: %w", node.Schema, node.Name, err)
				}
				metadata.Columns[ColumnKey(opts)] = columns
			}
			if err := collect(node.Children); err != nil {
				return err
			}
		}
		return nil
	}
	if err := collect(structure); err != nil {
		return nil, err
	}
	return metadata, nil
}

// GetDDL reads one object's DDL live, for snapshots that skip bulk DDL collection.
func (c *Connection) GetDDL(opts *TableOptions) (string, error) {
	query := c.GetHelpers(opts)["DDL"]
	if strings.TrimSpace(query) == "" {
		return "", fmt.Errorf("no DDL helper for %s.%s", opts.Schema, opts.Table)
	}
	return c.queryDDL(query)
}

// queryDDL bypasses user query limits and result history. SHOW CREATE in MySQL
// returns the object name first, so select its named definition column.
func (c *Connection) queryDDL(query string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ddlQueryTimeout)
	defer cancel()
	rows, err := c.driver.Query(ctx, query)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	column := 0
	for i, name := range rows.Header() {
		switch strings.ToLower(name) {
		case "ddl", "create table", "create view":
			column = i
		}
	}
	var parts []string
	for rows.HasNext() {
		row, err := rows.Next()
		if err != nil {
			return "", err
		}
		if column >= len(row) {
			return "", fmt.Errorf("DDL column is absent from query result")
		}
		var ddl string
		switch value := row[column].(type) {
		case string:
			ddl = value
		case []byte:
			ddl = string(value)
		case nil:
			continue
		default:
			return "", fmt.Errorf("expected DDL text, got %T", value)
		}
		if strings.TrimSpace(ddl) != "" {
			parts = append(parts, ddl)
		}
	}
	if len(parts) == 0 {
		return "", fmt.Errorf("no DDL returned")
	}
	return strings.Join(parts, "\n"), nil
}
