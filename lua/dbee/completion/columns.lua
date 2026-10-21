-- Column-name completion for small prompt buffers, such as the result filter box.
local M = {}

---@type table<integer, string[]>
local buffers = {}

---@param bufnr integer
---@return boolean
function M.is_attached(bufnr)
  return buffers[bufnr] ~= nil and vim.api.nvim_buf_is_valid(bufnr)
end

-- Returns the 0-based start of the word before the cursor and columns containing it.
---@param bufnr integer
---@param cursor integer[] (1,0)-indexed cursor
---@return integer start -1 when there is nothing to complete
---@return table[] items complete-items
function M.complete(bufnr, cursor)
  local columns = buffers[bufnr]
  if not columns then
    return -1, {}
  end
  local line = vim.api.nvim_buf_get_lines(bufnr, cursor[1] - 1, cursor[1], false)[1] or ""
  local before = line:sub(1, cursor[2])
  -- "WHERE:" and "ORDER BY:" labels are not part of the clause
  if not before:find(":", 1, true) then
    return -1, {}
  end
  local word = before:match("[%w_\128-\255]*$")
  local items = {}
  for _, name in ipairs(columns) do
    if name:lower():find(word:lower(), 1, true) then
      items[#items + 1] = { word = name, abbr = name, menu = "column", kind = "c", user_data = "dbee" }
    end
  end
  return #before - #word, items
end

function M.omnifunc(findstart, _)
  local start, items = M.complete(vim.api.nvim_get_current_buf(), vim.api.nvim_win_get_cursor(0))
  if findstart == 1 then
    return start
  end
  return { words = items, refresh = "always" }
end

-- Offers the given column names while typing in bufnr. Blink users get them through
-- the dbee.completion.blink source; others get built-in completion.
---@param bufnr integer
---@param columns string[]
function M.attach(bufnr, columns)
  buffers[bufnr] = columns
  vim.bo[bufnr].omnifunc = "v:lua.require'dbee.completion.columns'.omnifunc"
  local group = vim.api.nvim_create_augroup("DbeeColumnCompletion" .. bufnr, { clear = true })
  vim.api.nvim_create_autocmd("BufWipeout", {
    buffer = bufnr,
    group = group,
    once = true,
    callback = function()
      buffers[bufnr] = nil
      vim.api.nvim_del_augroup_by_id(group)
    end,
  })
  if package.loaded["blink.cmp"] then
    return
  end
  vim.api.nvim_create_autocmd("TextChangedI", {
    buffer = bufnr,
    group = group,
    callback = function()
      local start, items = M.complete(bufnr, vim.api.nvim_win_get_cursor(0))
      local col = vim.api.nvim_win_get_cursor(0)[2]
      if start >= 0 and start < col and #items > 0 then
        vim.fn.complete(start + 1, items)
      end
    end,
  })
end

return M
