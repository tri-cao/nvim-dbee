package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/neovim/go-client/nvim"

	"github.com/kndndrj/nvim-dbee/dbee/adapters"
	"github.com/kndndrj/nvim-dbee/dbee/core"
	"github.com/kndndrj/nvim-dbee/dbee/core/format"
	"github.com/kndndrj/nvim-dbee/dbee/metadata"
	"github.com/kndndrj/nvim-dbee/dbee/plugin"
)

const callLogFileName = "/tmp/dbee-calllog.json"

type Handler struct {
	vim    *nvim.Nvim
	log    *plugin.Logger
	events *eventBus

	lookupConnection map[core.ConnectionID]*core.Connection
	lookupCall       map[core.CallID]*core.Call
	callMu           sync.RWMutex

	currentConnectionID core.ConnectionID
	metadataCache       *metadata.Cache
	metadataMu          sync.Mutex
	metadataRefreshes   sync.Map
	metadataJobs        sync.WaitGroup
	metadataDatabases   sync.Map
}

type metadataDatabases struct {
	current   string
	available []string
}

func New(vim *nvim.Nvim, logger *plugin.Logger) *Handler {
	h := &Handler{
		vim: vim,
		log: logger,
		events: &eventBus{
			vim: vim,
			log: logger,
		},

		lookupConnection: make(map[core.ConnectionID]*core.Connection),
		lookupCall:       make(map[core.CallID]*core.Call),
	}

	// A missing log is normal (first run, or /tmp was cleaned).
	if err := h.restoreCallLog(); err != nil && !errors.Is(err, os.ErrNotExist) {
		h.log.Infof("h.restoreCallLog: %s", err)
	}

	return h
}

func (h *Handler) Close() {
	h.metadataJobs.Wait()

	// wait for unfinished calls
	for _, c := range h.allCalls() {
		select {
		case <-c.Done():
		case <-time.After(10 * time.Second):
		}
	}

	// store call log
	err := h.storeCallLog()
	if err != nil {
		h.log.Infof("h.storeCallLog: %s", err)
	}

	// close connections
	for _, c := range h.lookupConnection {
		c.Close()
	}
	if h.metadataCache != nil {
		h.metadataCache.Close()
	}
}

func (h *Handler) CreateConnection(params *core.ConnectionParams) (core.ConnectionID, error) {
	c, err := adapters.NewConnection(params)
	if err != nil {
		return "", fmt.Errorf("adapters.NewConnection: %w", err)
	}

	_, ok := h.lookupConnection[c.GetID()]
	if ok {
		c.Close()
		return "", fmt.Errorf("connection with id already exists. id: %s", params.ID)
	}

	h.lookupConnection[c.GetID()] = c
	_ = h.SetCurrentConnection(c.GetID())

	return c.GetID(), nil
}

func (h *Handler) DeleteConnection(id core.ConnectionID) error {
	c, ok := h.lookupConnection[id]
	if !ok {
		return fmt.Errorf("connection with id does not exist. id: %s", id)
	}
	c.Close()
	delete(h.lookupConnection, id)
	return nil
}

func (h *Handler) GetConnections(ids []core.ConnectionID) []*core.Connection {
	var conns []*core.Connection

	for _, c := range h.lookupConnection {
		if len(ids) > 0 && !slices.Contains(ids, c.GetID()) {
			continue
		}
		conns = append(conns, c)
	}

	return conns
}

func (h *Handler) AddHelpers(typ string, helpers map[string]string) error {
	return new(adapters.Mux).AddHelpers(typ, helpers)
}

func (h *Handler) ConnectionGetHelpers(connID core.ConnectionID, opts *core.TableOptions) (map[string]string, error) {
	c, ok := h.lookupConnection[connID]
	if !ok {
		return nil, fmt.Errorf("unknown connection with id: %q", connID)
	}

	return c.GetHelpers(opts), nil
}

func (h *Handler) GetCurrentConnection() (*core.Connection, error) {
	c, ok := h.lookupConnection[h.currentConnectionID]
	if !ok {
		return nil, fmt.Errorf("current connection has not been set yet")
	}
	return c, nil
}

func (h *Handler) SetCurrentConnection(connID core.ConnectionID) error {
	_, ok := h.lookupConnection[connID]
	if !ok {
		return fmt.Errorf("unknown connection with id: %q", connID)
	}

	if h.currentConnectionID == connID {
		return nil
	}

	// update connection and trigger event
	h.currentConnectionID = connID
	h.events.CurrentConnectionChanged(connID)

	return nil
}

func (h *Handler) ConnectionExecute(connID core.ConnectionID, query string) (*core.Call, error) {
	c, ok := h.lookupConnection[connID]
	if !ok {
		return nil, fmt.Errorf("unknown connection with id: %q", connID)
	}

	changes := core.QueryMetadataChanges(query)
	var metadataDone sync.Once
	if len(changes) > 0 {
		// Reserve before execution so shutdown also waits for the completion
		// callback, which can run after Call.Done has closed.
		h.metadataJobs.Add(1)
	}
	call := c.Execute(query, func(state core.CallState, call *core.Call) {
		if err := call.Err(); err != nil {
			h.log.Errorf("cl.Err: %s", err)
		}

		h.events.CallStateChanged(call)
		if len(changes) > 0 {
			switch state {
			case core.CallStateArchived, core.CallStateExecutingFailed, core.CallStateRetrievingFailed,
				core.CallStateArchiveFailed, core.CallStateCanceled, core.CallStateOverwritten:
				metadataDone.Do(func() {
					defer h.metadataJobs.Done()
					if state == core.CallStateArchived && call.Err() == nil {
						h.refreshQueryMetadata(c, changes)
					}
				})
			}
		}
	})

	// add to lookup
	h.rememberCall(call)

	// update current call and conn
	_ = h.SetCurrentConnection(connID)

	return call, nil
}

func (h *Handler) ConnectionGetCalls(connID core.ConnectionID) ([]*core.Call, error) {
	_, ok := h.lookupConnection[connID]
	if !ok {
		return nil, fmt.Errorf("unknown connection with id: %q", connID)
	}

	var calls []*core.Call
	for _, c := range h.GetCalls() {
		if c.GetConnectionID() == connID {
			calls = append(calls, c)
		}
	}

	return calls, nil
}

func (h *Handler) ConnectionGetParams(connID core.ConnectionID) (*core.ConnectionParams, error) {
	c, ok := h.lookupConnection[connID]
	if !ok {
		return nil, fmt.Errorf("unknown connection with id: %q", connID)
	}

	return c.GetParams(), nil
}

func (h *Handler) ConnectionGetStructure(connID core.ConnectionID) ([]*core.Structure, error) {
	c, ok := h.lookupConnection[connID]
	if !ok {
		return nil, fmt.Errorf("unknown connection with id: %q", connID)
	}

	snapshot, err := h.connectionMetadata(c, false)
	if err != nil {
		return nil, fmt.Errorf("connection metadata: %w", err)
	}

	return snapshot.Structure, nil
}

func (h *Handler) ConnectionGetColumns(connID core.ConnectionID, opts *core.TableOptions) ([]*core.Column, error) {
	c, ok := h.lookupConnection[connID]
	if !ok {
		return nil, fmt.Errorf("unknown connection with id: %q", connID)
	}

	if opts == nil {
		return nil, errors.New("opts cannot be nil")
	}
	snapshot, err := h.connectionMetadata(c, false)
	if err != nil {
		return nil, err
	}

	columns, ok := snapshot.Columns[core.ColumnKey(opts)]
	if !ok {
		return nil, fmt.Errorf("table %s.%s is absent from cached metadata; refresh the connection metadata", opts.Schema, opts.Table)
	}
	return columns, nil
}

// ConnectionGetDDL reads DDL from the shared metadata snapshot.
func (h *Handler) ConnectionGetDDL(connID core.ConnectionID, opts *core.TableOptions) (string, error) {
	c, ok := h.lookupConnection[connID]
	if !ok {
		return "", fmt.Errorf("unknown connection with id: %q", connID)
	}
	if opts == nil {
		return "", errors.New("opts cannot be nil")
	}
	return h.connectionDDL(c, opts)
}

// ConnectionGetDDLAsync reads DDL in the background and reports it through the
// ddl_loaded event, so a live lookup on a slow database never blocks the UI.
func (h *Handler) ConnectionGetDDLAsync(connID core.ConnectionID, opts *core.TableOptions, requestID string) error {
	c, ok := h.lookupConnection[connID]
	if !ok {
		return fmt.Errorf("unknown connection with id: %q", connID)
	}
	if opts == nil {
		return errors.New("opts cannot be nil")
	}
	h.metadataJobs.Add(1)
	go func() {
		defer h.metadataJobs.Done()
		ddl, err := h.connectionDDL(c, opts)
		h.events.DDLLoaded(requestID, ddl, err)
	}()
	return nil
}

func (h *Handler) connectionDDL(c *core.Connection, opts *core.TableOptions) (string, error) {
	snapshot, err := h.connectionMetadata(c, false)
	if err != nil {
		return "", err
	}
	ddl, ok := snapshot.DDL[core.ColumnKey(opts)]
	if !ok {
		// Adapters may skip bulk DDL collection; read just this object's DDL.
		live, err := c.GetDDL(opts)
		if err == nil {
			return live, nil
		}
		return "", fmt.Errorf("DDL for %s.%s is unavailable in cached metadata: %w", opts.Schema, opts.Table, err)
	}
	return ddl, nil
}

func (h *Handler) connectionMetadata(c *core.Connection, refresh bool, scopes ...*core.MetadataScope) (*core.Metadata, error) {
	h.metadataMu.Lock()
	defer h.metadataMu.Unlock()
	if h.metadataCache == nil {
		var stateDir string
		if err := h.vim.Call("stdpath", &stateDir, "state"); err != nil {
			return nil, err
		}
		cache, err := metadata.Open(filepath.Join(stateDir, "dbee", "metadata.sqlite3"))
		if err != nil {
			return nil, fmt.Errorf("open metadata cache: %w", err)
		}
		h.metadataCache = cache
	}
	if refresh && len(scopes) > 0 && scopes[0] != nil && len(scopes[0].Path) > 0 {
		scope := scopes[0]
		return h.metadataCache.Update(c.MetadataCacheKey(), c.GetMetadata, func(previous *core.Metadata) (*core.Metadata, error) {
			fresh, err := c.GetMetadataScope(scope)
			if err != nil {
				return nil, err
			}
			if fresh == nil || fresh.Columns == nil || fresh.DDL == nil {
				return nil, errors.New("incomplete metadata snapshot")
			}
			return core.MergeMetadataScope(previous, fresh, scope.Path), nil
		})
	}
	return h.metadataCache.Get(c.MetadataCacheKey(), refresh, c.GetMetadata)
}

func (h *Handler) ConnectionRefreshMetadata(connID core.ConnectionID, scopes ...*core.MetadataScope) ([]*core.Structure, error) {
	c, ok := h.lookupConnection[connID]
	if !ok {
		return nil, fmt.Errorf("unknown connection with id: %q", connID)
	}
	snapshot, err := h.connectionMetadata(c, true, scopes...)
	if err != nil {
		return nil, fmt.Errorf("refresh metadata: %w", err)
	}
	return snapshot.Structure, nil
}

// ConnectionLoadMetadataAsync loads the persistent snapshot, fetching only on a
// cache miss, and warms the database selector without blocking the UI.
func (h *Handler) ConnectionLoadMetadataAsync(connID core.ConnectionID) error {
	return h.connectionMetadataAsync(connID, false, nil)
}

// ConnectionRefreshMetadataAsync refreshes the snapshot without blocking the UI.
func (h *Handler) ConnectionRefreshMetadataAsync(connID core.ConnectionID, scopes ...*core.MetadataScope) error {
	var scope *core.MetadataScope
	if len(scopes) > 0 {
		scope = scopes[0]
	}
	return h.connectionMetadataAsync(connID, true, scope)
}

func (h *Handler) connectionMetadataAsync(connID core.ConnectionID, refresh bool, scope *core.MetadataScope) error {
	c, ok := h.lookupConnection[connID]
	if !ok {
		return fmt.Errorf("unknown connection with id: %q", connID)
	}
	// Requests for the same subtree share one job; distinct subtrees may queue.
	key := string(connID)
	if scope != nil {
		path, err := json.Marshal(scope.Path)
		if err != nil {
			return err
		}
		key += string(path)
	}
	if _, loaded := h.metadataRefreshes.LoadOrStore(key, true); loaded {
		return nil
	}
	h.events.MetadataRefreshStateChanged(connID, scope, true, nil)
	h.metadataJobs.Add(1)
	go func() {
		defer h.metadataJobs.Done()
		_, err := h.connectionMetadata(c, refresh, scope)
		if err == nil {
			var current string
			var available []string
			current, available, err = c.ListDatabases()
			if errors.Is(err, core.ErrDatabaseSwitchingNotSupported) {
				err = nil
			}
			if err == nil {
				h.metadataDatabases.Store(c.MetadataCacheKey(), metadataDatabases{current, available})
			}
		}
		if err != nil {
			if refresh {
				err = fmt.Errorf("refresh metadata: %w", err)
			} else {
				err = fmt.Errorf("load metadata: %w", err)
			}
		}
		h.events.MetadataRefreshStateChanged(connID, scope, false, err)
		h.metadataRefreshes.Delete(key)
	}()
	return nil
}

func (h *Handler) ConnectionListDatabases(connID core.ConnectionID) (current string, available []string, err error) {
	c, ok := h.lookupConnection[connID]
	if !ok {
		return "", nil, fmt.Errorf("unknown connection with id: %q", connID)
	}
	if cached, ok := h.metadataDatabases.Load(c.MetadataCacheKey()); ok {
		databases := cached.(metadataDatabases)
		return databases.current, databases.available, nil
	}

	currentDB, availableDBs, err := c.ListDatabases()
	if err != nil {
		if errors.Is(err, core.ErrDatabaseSwitchingNotSupported) {
			return "", []string{}, nil
		}
		return "", nil, fmt.Errorf("c.ListDatabases: %w", err)
	}

	return currentDB, availableDBs, nil
}

func (h *Handler) ConnectionSelectDatabase(connID core.ConnectionID, database string) error {
	c, ok := h.lookupConnection[connID]
	if !ok {
		return fmt.Errorf("unknown connection with id: %q", connID)
	}

	previousKey := c.MetadataCacheKey()
	err := c.SelectDatabase(database)
	if err != nil {
		return fmt.Errorf("c.SelectDatabase: %w", err)
	}
	h.metadataDatabases.Delete(previousKey)
	h.metadataDatabases.Delete(c.MetadataCacheKey())
	h.events.DatabaseSelected(connID, database)

	return nil
}

func (h *Handler) CallCancel(callID core.CallID) error {
	call, ok := h.findCall(callID)
	if !ok {
		return fmt.Errorf("unknown call with id: %q", callID)
	}

	call.Cancel()
	return nil
}

func (h *Handler) CallDisplayResult(callID core.CallID, buffer nvim.Buffer, from, to int) (int, error) {
	call, ok := h.findCall(callID)
	if !ok {
		return 0, fmt.Errorf("unknown call with id: %q", callID)
	}

	res, err := call.GetResult()
	if err != nil {
		return 0, fmt.Errorf("call.GetResult: %w", err)
	}

	text, err := res.Format(newDisplayTable(h.vim), from, to)
	if err != nil {
		return 0, fmt.Errorf("res.Format: %w", err)
	}

	_, err = newBuffer(h.vim, buffer).Write(text)
	if err != nil {
		return 0, fmt.Errorf("buffer.Write: %w", err)
	}

	return res.Len(), nil
}

func (h *Handler) CallStoreResult(callID core.CallID, fmat, out string, from, to int, arg ...any) error {
	stat, ok := h.findCall(callID)
	if !ok {
		return fmt.Errorf("unknown call with id: %q", callID)
	}

	var formatter core.Formatter
	switch fmat {
	case "json":
		formatter = format.NewJSON()
	case "csv":
		formatter = format.NewCSV()
	case "table":
		formatter = newTable()
	default:
		return fmt.Errorf("store output: %q is not supported", fmat)
	}

	writer, cleanup, err := h.getStoreWriter(out, arg...)
	if err != nil {
		return err
	}
	defer cleanup()

	res, err := stat.GetResult()
	if err != nil {
		return fmt.Errorf("stat.GetResult: %w", err)
	}

	text, err := res.Format(formatter, from, to)
	if err != nil {
		return fmt.Errorf("res.Format: %w", err)
	}

	_, err = writer.Write(text)
	if err != nil {
		return fmt.Errorf("buffer.Write: %w", err)
	}

	return nil
}

func (h *Handler) getStoreWriter(output string, arg ...any) (writer io.Writer, cleanup func(), err error) {
	switch output {
	case "file":
		if len(arg) < 1 || arg[0] == "" {
			return nil, func() {}, fmt.Errorf("no output path provided")
		}

		path, ok := arg[0].(string)
		if !ok {
			return nil, func() {}, fmt.Errorf("invalid output path: not a string")
		}

		writer, err := os.Create(path)
		if err != nil {
			return nil, func() {}, err
		}

		return writer, func() { writer.Close() }, nil
	case "buffer":
		if len(arg) < 1 {
			return nil, func() {}, fmt.Errorf("no buffer provided")
		}

		// msgpack may decode small integers as any int/uint width
		var buf int64
		switch v := arg[0].(type) {
		case int:
			buf = int64(v)
		case int8:
			buf = int64(v)
		case int16:
			buf = int64(v)
		case int32:
			buf = int64(v)
		case int64:
			buf = v
		case uint:
			buf = int64(v)
		case uint8:
			buf = int64(v)
		case uint16:
			buf = int64(v)
		case uint32:
			buf = int64(v)
		case uint64:
			buf = int64(v)
		case string:
			parsed, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return nil, func() {}, err
			}
			buf = parsed
		default:
			return nil, func() {}, fmt.Errorf("buffer number not an int")
		}

		return newBuffer(h.vim, nvim.Buffer(buf)), func() {}, nil

	case "yank":
		register := ""
		if len(arg) > 0 {
			register, _ = arg[0].(string)
		}

		return newYankRegister(h.vim, register), func() {}, nil
	}

	return nil, func() {}, fmt.Errorf("store output: %q is not supported", output)
}
