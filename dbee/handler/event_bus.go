package handler

import (
	"fmt"

	"github.com/neovim/go-client/nvim"

	"github.com/kndndrj/nvim-dbee/dbee/core"
	"github.com/kndndrj/nvim-dbee/dbee/plugin"
)

type eventBus struct {
	vim *nvim.Nvim
	log *plugin.Logger
}

func (eb *eventBus) callLua(event string, data string) {
	err := eb.vim.ExecLua(fmt.Sprintf(`require("dbee.handler.__events").trigger(%q, %s)`, event, data), nil)
	if err != nil {
		eb.log.Infof("eb.vim.ExecLua: %s", err)
	}
}

func (eb *eventBus) CallStateChanged(call *core.Call) {
	errMsg := "nil"
	if err := call.Err(); err != nil {
		errMsg = fmt.Sprintf("[[%s]]", err.Error())
	}

	data := fmt.Sprintf(`{
		call = {
			id = %q,
			connection_id = %q,
			query = %q,
			state = %q,
			time_taken_us = %d,
			timestamp_us = %d,
			error = %s,
		},
	}`, call.GetID(),
		call.GetConnectionID(),
		call.GetQuery(),
		call.GetState().String(),
		call.GetTimeTaken().Microseconds(),
		call.GetTimestamp().UnixMicro(),
		errMsg)

	eb.callLua("call_state_changed", data)
}

func (eb *eventBus) CurrentConnectionChanged(id core.ConnectionID) {
	data := fmt.Sprintf(`{
		conn_id = %q,
	}`, id)

	eb.callLua("current_connection_changed", data)
}

func (eb *eventBus) MetadataRefreshStateChanged(id core.ConnectionID, scope *core.MetadataScope, refreshing bool, err error) {
	errMsg := "nil"
	if err != nil {
		errMsg = fmt.Sprintf("%q", err.Error())
	}
	nodeID := string(id)
	if scope != nil && scope.NodeID != "" {
		nodeID = scope.NodeID
	}
	eb.callLua("metadata_refresh_state_changed", fmt.Sprintf(`{
		conn_id = %q,
		node_id = %q,
		refreshing = %t,
		error = %s,
	}`, id, nodeID, refreshing, errMsg))
}

// DDLLoaded reports an async DDL lookup. Data goes as an ExecLua argument
// because DDL text can hold any characters, which %q can't always escape for Lua.
func (eb *eventBus) DDLLoaded(requestID string, ddl string, err error) {
	data := map[string]any{"request_id": requestID, "ddl": ddl}
	if err != nil {
		data["error"] = err.Error()
	}
	if err := eb.vim.ExecLua(`require("dbee.handler.__events").trigger("ddl_loaded", ...)`, nil, data); err != nil {
		eb.log.Infof("eb.vim.ExecLua: %s", err)
	}
}

// DatabaseSelected is called when the selected database of a connection is changed.
// Sends the new database name along with affected connection ID to the lua event handler.
func (eb *eventBus) DatabaseSelected(id core.ConnectionID, dbname string) {
	data := fmt.Sprintf(`{
		conn_id = %q,
		database_name = %q,
	}`, id, dbname)

	eb.callLua("database_selected", data)
}
