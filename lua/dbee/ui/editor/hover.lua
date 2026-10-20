local M = {}

local provider

-- Falls back to what K does without DBee: LSP hover when available, else keywordprg.
local function fallback(bufnr)
  if #vim.lsp.get_clients { bufnr = bufnr } > 0 then
    vim.lsp.buf.hover()
  else
    vim.cmd("normal! K")
  end
end

---Open a floating preview with a table's DDL.
---@param handler Handler
---@param conn_id connection_id
---@param opts { table: string, schema: string, materialization: string }
---@param name string display name
function M.show_table_ddl(handler, conn_id, opts, name)
  local ok, ddl = pcall(handler.connection_get_ddl, handler, conn_id, opts)
  if not ok or type(ddl) ~= "string" or ddl == "" then
    vim.notify("DDL unavailable for " .. name .. (ok and "" or ": " .. tostring(ddl)), vim.log.levels.WARN, { title = "dbee" })
    return
  end
  vim.lsp.util.open_floating_preview(vim.split(ddl, "\n", { plain = true }), "sql", {
    border = "rounded",
    title = " " .. name .. " ",
    focus_id = "dbee_table_ddl",
    max_width = math.floor(vim.o.columns * 0.8),
    max_height = math.floor(vim.o.lines * 0.7),
  })
end

---Show a hover with the DDL of the table under the cursor.
---Works in scratchpads and ordinary SQL files, using DBee's active connection.
---@param handler? Handler defaults to the API handler
---@param completion? table provider with table_at_cursor, defaults to a shared one
function M.show(handler, completion)
  local bufnr = vim.api.nvim_get_current_buf()
  if not handler then
    local ok, state_handler = pcall(function()
      return require("dbee.api.state").handler()
    end)
    if not ok then
      return fallback(bufnr)
    end
    handler = state_handler
  end
  if not completion then
    provider = provider or require("dbee.completion").new(handler)
    completion = provider
  end

  local pos = vim.api.nvim_win_get_cursor(0)
  local lines = vim.api.nvim_buf_get_lines(bufnr, 0, -1, false)
  local offset = 0
  for row = 1, pos[1] - 1 do
    offset = offset + #lines[row] + 1
  end
  local opts, name = completion:table_at_cursor(table.concat(lines, "\n"), offset + pos[2] + 1)
  if not opts then
    if name then
      vim.notify(name, vim.log.levels.WARN, { title = "dbee" })
      return
    end
    return fallback(bufnr)
  end

  M.show_table_ddl(handler, handler:get_current_connection().id, opts, name)
end

---Map K to the DDL hover in ordinary SQL files. Scratchpads get it from editor mappings.
function M.setup_sql_files()
  local group = vim.api.nvim_create_augroup("DbeeSqlFileHover", { clear = true })
  local function attach(bufnr)
    if vim.bo[bufnr].buftype == "" then
      vim.keymap.set("n", "K", function()
        M.show()
      end, { buffer = bufnr, desc = "Show table DDL" })
    end
  end
  vim.api.nvim_create_autocmd("FileType", {
    group = group,
    pattern = { "sql", "mysql", "plsql" },
    callback = function(args)
      attach(args.buf)
    end,
  })
  for _, bufnr in ipairs(vim.api.nvim_list_bufs()) do
    if vim.api.nvim_buf_is_loaded(bufnr) and ({ sql = true, mysql = true, plsql = true })[vim.bo[bufnr].filetype] then
      attach(bufnr)
    end
  end
end

return M
