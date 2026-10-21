local M = {}

local table_types = {
  table = true,
  view = true,
  materialized_view = true,
  streaming_table = true,
  managed = true,
  sink = true,
  source = true,
}

local function notify(message)
  vim.notify(message, vim.log.levels.WARN, { title = "DBee search" })
end

-- Connections whose background metadata load finished; set by the event below.
local loaded_at = {}
local listening = false

local function listen(handler)
  if listening then
    return
  end
  listening = true
  handler:register_event_listener("metadata_refresh_state_changed", function(data)
    -- Whole-connection loads report node_id == conn_id; subtree refreshes use a node id.
    if not data.refreshing and (not data.node_id or data.node_id == data.conn_id) then
      loaded_at[data.conn_id] = { error = data.error }
    end
  end)
end

-- Load a connection's snapshot in the Go backend without blocking the UI.
-- Returns true when the snapshot is ready to be read from cache.
local function load_metadata(handler, ctx, conn)
  loaded_at[conn.id] = nil
  -- Vimscript functions can't be called from the picker's fast-event context.
  local started, err = ctx.async:schedule(function()
    return pcall(handler.connection_load_metadata_async, handler, conn.id)
  end)
  if not started then
    notify("Cannot load metadata for " .. conn.name .. ": " .. tostring(err))
    return false
  end
  local deadline = vim.uv.hrtime() + 120e9
  while not loaded_at[conn.id] do
    if ctx.picker.closed or vim.uv.hrtime() > deadline then
      return false
    end
    ctx.async:sleep(50)
  end
  return not loaded_at[conn.id].error
end

-- Keep connection IDs and adapter table options separate from display paths.
local function structures(conn, nodes, path, sql_path, emit)
  if not nodes or nodes == vim.NIL then
    return
  end
  for _, node in ipairs(nodes) do
    local name = path ~= "" and (path .. " / " .. node.name) or node.name
    local sql_name = sql_path ~= "" and (sql_path .. "." .. node.name) or node.name
    local kind = node.type
    local opts
    if table_types[kind] then
      opts = { table = node.name, schema = node.schema or sql_path, materialization = kind }
      if path == "" and opts.schema ~= "" then
        name = opts.schema .. " / " .. node.name
      end
    elseif kind == "schema" or kind == "dataset" or kind == "" or kind == nil then
      kind = conn.type == "bigquery" and "dataset" or "schema"
    end
    if opts or kind == "schema" or kind == "dataset" then
      emit {
        text = conn.name .. " / " .. name .. " [" .. kind .. "]",
        kind = kind,
        conn_id = conn.id,
        table_opts = opts,
      }
    end
    structures(conn, node.children, name, sql_name, emit)
  end
end

---@param handler Handler
---@param editor EditorUI
---@param result ResultUI
---@param open_ui fun()
---@param pattern? string
function M.open(handler, editor, result, open_ui, pattern)
  local ok, snacks = pcall(require, "snacks")
  if not ok or not snacks.picker then
    notify("Search requires folke/snacks.nvim with picker enabled")
    return
  end

  listen(handler)
  return snacks.picker.pick {
    title = "DBee search",
    pattern = pattern or "",
    live = false,
    auto_confirm = false,
    layout = { preview = true },
    matcher = { file_pos = false },
    -- Load each metadata snapshot once; typing only filters the emitted items.
    finder = function(_, ctx)
      return function(emit)
        local connections = ctx.async:schedule(function()
          local ret, seen = {}, {}
          for _, source in ipairs(handler:get_sources()) do
            for _, conn in ipairs(handler:source_get_connections(source:name())) do
              if not seen[conn.id] then
                seen[conn.id] = true
                ret[#ret + 1] = conn
              end
            end
          end
          return ret
        end)
        for _, conn in ipairs(connections) do
          emit { text = conn.name .. " [connection]", kind = "connection", conn_id = conn.id }
        end
        for _, conn in ipairs(connections) do
          -- The snapshot is now cached, so the structure call below is cheap.
          local nodes = load_metadata(handler, ctx, conn) and ctx.async:schedule(function()
            if ctx.picker.closed then
              return {}
            end
            local loaded, structure = pcall(handler.connection_get_structure, handler, conn.id)
            if not loaded then
              notify("Cannot load metadata for " .. conn.name .. ": " .. tostring(structure))
              return {}
            end
            return structure
          end) or {}
          structures(conn, nodes, "", "", emit)
        end
      end
    end,
    format = "text",
    preview = function(ctx)
      ctx.preview:reset()
      if not ctx.item.table_opts then
        return
      end
      -- Read DDL only for the selected table, and reuse it while browsing.
      -- The lookup may hit a slow database, so it runs in the background.
      local item, picker = ctx.item, ctx.picker
      if not item.ddl_lines and not item.ddl_loading then
        item.ddl_loading = true
        local function store(ddl, err)
          item.ddl_loading = nil
          if type(ddl) == "string" and ddl ~= "" then
            item.ddl_lines = vim.split(ddl, "\n", { plain = true })
            item.ddl_available = true
          else
            item.ddl_lines = { "DDL unavailable", err and tostring(err) or "" }
          end
        end
        local function done(ddl, err)
          store(ddl, err)
          -- Redraw only if the user is still on this item.
          if not picker.closed and picker:current { resolve = false } == item then
            picker.preview:show(picker, { force = true })
          end
        end
        local started, err = pcall(handler.connection_get_ddl_async, handler, item.conn_id, item.table_opts, done)
        if not started then
          store(nil, err)
        end
      end
      ctx.preview:set_title("DDL")
      if not item.ddl_lines then
        ctx.preview:set_lines { "Loading DDL…" }
        return
      end
      ctx.preview:set_lines(ctx.item.ddl_lines)
      if ctx.item.ddl_available then
        ctx.preview:highlight { ft = "sql" }
      end
    end,
    confirm = function(picker, item)
      if not item then
        return
      end
      picker:close()
      -- Wait for Snacks to finish closing its windows before opening DBee.
      vim.schedule(function()
        local selected, err = pcall(function()
          open_ui()
          if item.table_opts then
            local helpers = handler:connection_get_helpers(item.conn_id, item.table_opts)
            if not helpers.List or helpers.List == "" then
              notify("No List query available for " .. item.text)
              return
            end
            handler:set_current_connection(item.conn_id)
            result:set_call(handler:connection_execute(item.conn_id, helpers.List))
          else
            editor:open_connection_scratchpad(item.conn_id)
          end
        end)
        if not selected then
          notify(tostring(err))
        end
      end)
    end,
  }
end

return M
