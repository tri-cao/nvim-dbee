-- Run: nvim --headless -u NONE -i NONE -l tests/layout_buffer_redirect.lua
vim.opt.runtimepath:prepend(vim.fn.fnamemodify(debug.getinfo(1).source:sub(2), ":h:h"))

local panels = {}
local note_buf = vim.api.nvim_create_buf(true, false)
vim.api.nvim_buf_set_name(note_buf, vim.fn.tempname() .. ".sql")
local current_note

local ui = {}
for _, name in ipairs { "editor", "result", "drawer", "call_log" } do
  local buf = vim.api.nvim_create_buf(false, true)
  vim.bo[buf].buftype = "nofile"
  panels[name] = buf
  ui[name .. "_show"] = function(win)
    vim.api.nvim_win_set_buf(win, buf)
  end
end
ui.editor_search_note_with_buf = function(buf)
  return buf == note_buf and { id = "note" } or nil
end
ui.editor_search_note_with_file = function() end
ui.editor_set_current_note = function(id)
  current_note = id
end
package.loaded["dbee.api.ui"] = ui

local layout = require("dbee.layouts").Default:new()
layout:open()

-- Simulate a bufferline click while the result window is focused.
vim.api.nvim_set_current_win(layout.windows.result)
vim.cmd("buffer " .. note_buf)
vim.wait(100, function()
  return current_note ~= nil
end)

assert(vim.api.nvim_win_get_buf(layout.windows.result) == panels.result, "result window lost its buffer")
assert(vim.api.nvim_win_get_buf(layout.windows.editor) == note_buf, "buffer was not opened in the editor")
assert(vim.api.nvim_get_current_win() == layout.windows.editor, "focus did not move to the editor")
assert(current_note == "note", "editor note was not selected")

print("ok")
