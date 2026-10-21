-- Run from the repository root: nvim --headless -u NONE -i NONE -l tests/result_filter.lua
vim.opt.runtimepath:prepend(vim.fn.getcwd())
vim.o.lines = 30
vim.o.columns = 120
vim.api.nvim_list_uis = function()
  return { { width = 120, height = 30 } }
end

local ResultUI = require("dbee.ui.result")
require("dbee.ui.common.floats").configure()
package.loaded["dbee.api.ui"] = {}
local opts = vim.deepcopy(require("dbee.config").default.result)
opts.focus_result = false
local listeners, executions = {}, {}
local handler = {
  register_event_listener = function(_, name, callback)
    listeners[name] = callback
  end,
  connection_execute = function(_, id, query)
    local call =
      { id = "f-" .. (#executions + 1), connection_id = id, query = query, state = "archived", time_taken_us = 1 }
    executions[#executions + 1] = call
    return call
  end,
  call_display_result = function(_, _, bufnr)
    vim.bo[bufnr].modifiable = true
    vim.api.nvim_buf_set_lines(bufnr, 0, -1, false, { "     │ a", "─────┼──", "   1 │ x" })
    vim.bo[bufnr].modifiable = false
    return 1
  end,
}
local ui = ResultUI:new(handler, opts)
local parent = vim.api.nvim_get_current_win()
local base = "select * from t -- trailing comment\n;  "
ui:set_call { id = "base", connection_id = "c1", query = base, state = "archived", time_taken_us = 1 }
ui:show(parent)

-- fill the box and submit it like a user would
local function submit(where, order_by)
  vim.api.nvim_set_current_win(parent)
  ui:do_action("filter")
  local buf = vim.api.nvim_get_current_buf()
  assert(buf ~= ui.bufnr, "filter box did not open")
  assert(vim.api.nvim_win_get_cursor(0)[1] == 1, "cursor did not start on the WHERE line")
  vim.cmd("stopinsert")
  -- columns from the result header complete inside clauses, not in their labels
  local columns = require("dbee.completion.columns")
  vim.api.nvim_buf_set_lines(buf, 0, 1, false, { "WHERE: x = 1 and A" })
  local start, items = columns.complete(buf, { 1, 18 })
  assert(start == 17 and #items == 1 and items[1].word == "a", "result column was not suggested")
  assert(#select(2, columns.complete(buf, { 1, 12 })) == 0, "suggested a column not containing the word")
  assert(columns.complete(buf, { 1, 3 }) == -1, "suggested columns in the WHERE label")
  vim.api.nvim_buf_set_lines(buf, 0, -1, false, { "WHERE: " .. where, "ORDER BY: " .. order_by })
  vim.cmd("write")
  vim.wait(100, function()
    return false
  end)
end

submit("where id > 5", "ORDER BY name desc")
local q = executions[1]
assert(q.connection_id == "c1", "filter ran on the wrong connection")
assert(
  q.query == "SELECT * FROM (\nselect * from t -- trailing comment\n) dbee_filter\nWHERE id > 5\nORDER BY name desc",
  "unexpected filtered query: " .. q.query
)
assert(ui:get_call().id == "f-1", "filtered result not displayed")
assert(vim.wo[parent].winbar:find("WHERE id > 5 ORDER BY name desc", 1, true), "winbar lacks filter")

-- editing reuses the base query instead of nesting
submit("id > 5", "")
assert(
  executions[2].query:find("^SELECT %* FROM %(\nselect") and not executions[2].query:find("ORDER BY"),
  executions[2].query
)

-- refresh keeps the filter
ui:do_action("refresh")
assert(executions[3].query == executions[2].query and ui.filter, "refresh dropped the filter")

-- clearing both restores the original query
submit("", "")
assert(executions[4].query == base and not ui.filter, "clearing did not restore the base query")
assert(not vim.wo[parent].winbar:find("WHERE", 1, true), "winbar kept the filter")

-- a new query drops the filter
submit("a = 1", "")
ui:set_call { id = "other", connection_id = "c1", query = "select 2", state = "archived", time_taken_us = 1 }
assert(not ui.filter, "new query kept the old filter")
print("Result filter: all checks passed")
