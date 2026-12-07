local config = {}

---@mod dbee.ref.config Dbee Configuration

-- Configuration object.
---@class Config
---@field default_connection? string
---@field sources? Source[] list of connection sources
---@field extra_helpers? table<string, table<string, string>>
---@field float_options? table<string, any>
---@field drawer? drawer_config
---@field editor? editor_config
---@field result? result_config
---@field call_log? call_log_config
---@field window_layout? Layout

---@class Candy
---@field icon string
---@field icon_highlight string
---@field text_highlight string

---Keymap options.
---@alias key_mapping { key: string, mode: string|string[], opts: table, action: string|fun() }

---@divider -

---Configuration for result UI tile.
---@alias result_config { focus_result: boolean, pin_header: boolean, hscroll_step: integer, hscroll_mouse_step: integer, mappings: key_mapping[], page_size: integer, progress: progress_config, window_options: table<string, any>, buffer_options: table<string, any> }

---Configuration for editor UI tile.
---@alias editor_config { directory: string, mappings: key_mapping[], completion: completion_config, hover_sql_files: boolean, window_options: table<string, any>, buffer_options: table<string, any> }

---SQL editor completion options.
---@alias completion_config { enabled: boolean, auto: boolean, delay: integer }

---Configuration for call log UI tile.
---@alias call_log_config { mappings: key_mapping[], disable_candies: boolean, candies: table<string, Candy>, window_options: table<string, any>, buffer_options: table<string, any> }

---Configuration for drawer UI tile.
---@alias drawer_config { disable_candies: boolean, candies: table<string, Candy>, mappings: key_mapping[], disable_help: boolean, window_options: table<string, any>, buffer_options: table<string, any> }

---@divider -

-- DOCGEN_START
---Default configuration.
---To see defaults, run :lua= require"dbee.config".default
---@type Config config
config.default = {
  -- you can specify an optional default connection id and it will be the active one
  -- when dbee starts
  default_connection = nil,
  -- loads connections from files and environment variables
  sources = {
    require("dbee.sources").EnvSource:new("DBEE_CONNECTIONS"),
    require("dbee.sources").FileSource:new(vim.fn.stdpath("state") .. "/dbee/persistence.json"),
  },
  -- extra table helpers per connection type
  -- every helper value is a go-template with values set for
  -- "Table", "Schema", "Materialization" and "Project" (BigQuery)
  extra_helpers = {
    -- example:
    -- ["postgres"] = {
    --   ["List All"] = "select * from {{ .Table }}",
    -- },
  },
  -- options passed to floating windows - :h nvim_open_win()
  float_options = {},

  -- drawer window config
  drawer = {
    -- these two option settings can be added to all UI elements and
    -- allow for passing specific window/buffer options.
    -- Note that you probably shouldn't be passing buffer options, since
    -- the functionality of the plugin might rely on them.
    -- TL;DR: only use this if you know what you are doing!
    window_options = {},
    buffer_options = {},

    -- deprecated: help is now a popup opened with show_help
    disable_help = false,
    -- mappings for the buffer
    mappings = {
      -- show all drawer keybindings in a popup
      { key = "?", mode = "n", action = "show_help" },
      -- cycle only through open scratchpads
      {
        key = "[b",
        mode = "n",
        action = function()
          require("dbee.api.ui").editor_do_action("prev_note")
        end,
        opts = { desc = "Previous scratchpad" },
      },
      {
        key = "]b",
        mode = "n",
        action = function()
          require("dbee.api.ui").editor_do_action("next_note")
        end,
        opts = { desc = "Next scratchpad" },
      },
      -- search all connections, schemas, datasets, and tables with Snacks picker
      { key = "/", mode = "n", action = "search" },
      -- add a connection to the selected source
      { key = "a", mode = "n", action = "add_connection" },
      -- edit the source file only when on a connection node
      { key = "e", mode = "n", action = "edit_source" },
      -- manually refresh drawer
      { key = "r", mode = "n", action = "refresh" },
      -- reload metadata for the connection, schema/dataset, or table under the cursor
      { key = "R", mode = "n", action = "refresh_metadata" },
      -- actions perform different stuff depending on the node:
      -- action_1 toggles a connection/schema, opens a note, or runs a table's List query
      { key = "<CR>", mode = "n", action = "action_1" },
      -- perform the primary action on the node under the mouse
      { key = "<2-LeftMouse>", mode = "n", action = "mouse_action" },
      -- action_2 renames a note or sets the connection as active manually
      { key = "cw", mode = "n", action = "action_2" },
      -- action_3 deletes a note or connection (removes connection from the file if you configured it like so)
      { key = "dd", mode = "n", action = "action_3" },
      -- copy the full path of a table/schema (project.dataset.table for BigQuery, schema.table otherwise)
      { key = "yy", mode = "n", action = "copy_path" },
      -- show the DDL of a table/view in a floating window
      { key = "K", mode = "n", action = "show_ddl" },
      -- open the connection's scratchpad and focus the editor
      { key = "o", mode = "n", action = "open_scratchpad" },
      -- mappings for menu popups:
      { key = "<CR>", mode = "n", action = "menu_confirm" },
      { key = "y", mode = "n", action = "menu_yank" },
      { key = "<Esc>", mode = "n", action = "menu_close" },
      { key = "q", mode = "n", action = "menu_close" },
    },
    -- icon settings:
    disable_candies = false,
    candies = {
      -- these are what's available for now:
      history = {
        icon = "",
        icon_highlight = "Constant",
        text_highlight = "",
      },
      note = {
        icon = "",
        icon_highlight = "Character",
        text_highlight = "",
      },
      connection = {
        icon = "󱘖",
        icon_highlight = "SpecialChar",
        text_highlight = "",
      },
      database_switch = {
        icon = "",
        icon_highlight = "Character",
        text_highlight = "",
      },
      schema = {
        icon = "",
        icon_highlight = "Removed",
        text_highlight = "",
      },
      table = {
        icon = "",
        icon_highlight = "Conditional",
        text_highlight = "",
      },
      streaming_table = {
        icon = "",
        icon_highlight = "Conditional",
        text_highlight = "",
      },
      managed = {
        icon = "",
        icon_highlight = "Conditional",
        text_highlight = "",
      },
      view = {
        icon = "",
        icon_highlight = "Debug",
        text_highlight = "",
      },
      materialized_view = {
        icon = "",
        icon_highlight = "Type",
        text_highlight = "",
      },
      sink = {
        icon = "",
        icon_highlight = "String",
        text_highlight = "",
      },
      column = {
        icon = "󰠵",
        icon_highlight = "WarningMsg",
        text_highlight = "",
      },
      add = {
        icon = "",
        icon_highlight = "String",
        text_highlight = "String",
      },
      edit = {
        icon = "󰏫",
        icon_highlight = "Directory",
        text_highlight = "Directory",
      },
      remove = {
        icon = "󰆴",
        icon_highlight = "SpellBad",
        text_highlight = "SpellBad",
      },
      help = {
        icon = "󰋖",
        icon_highlight = "Title",
        text_highlight = "Title",
      },
      source = {
        icon = "󰃖",
        icon_highlight = "MoreMsg",
        text_highlight = "MoreMsg",
      },

      -- if there is no type
      -- use this for normal nodes...
      none = {
        icon = " ",
        icon_highlight = "",
        text_highlight = "",
      },
      -- ...and use this for nodes with children
      none_dir = {
        icon = "",
        icon_highlight = "NonText",
        text_highlight = "",
      },

      -- chevron icons for expanded/closed nodes
      node_expanded = {
        icon = "",
        icon_highlight = "NonText",
        text_highlight = "",
      },
      node_closed = {
        icon = "",
        icon_highlight = "NonText",
        text_highlight = "",
      },
    },
  },

  -- results window config
  result = {
    -- see drawer comment.
    window_options = {},
    buffer_options = {},

    -- number of rows in the results set to display per page
    page_size = 100,

    -- whether to focus the result window after a query
    focus_result = true,

    -- keep column names visible when scrolling results (requires nowrap)
    pin_header = true,

    -- columns scrolled per horizontal trackpad event (0 = use 'mousescroll')
    hscroll_step = 4,
    -- columns scrolled per shift+mouse-wheel notch (0 = Neovim default: a whole screen width)
    hscroll_mouse_step = 4,

    -- progress (loading) screen options
    progress = {
      -- spinner to use in progress display
      spinner = { "⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏" },
      -- prefix to display before the timer
      text_prefix = "Executing...",
    },

    -- mappings for the buffer
    mappings = {
      -- show all result keybindings in a popup
      { key = "?", mode = "n", action = "show_help" },
      -- rerun the displayed query while keeping its previous results visible
      { key = "R", mode = "n", action = "refresh" },
      -- go to the connection's scratchpad with the displayed query appended
      { key = "gd", mode = "n", action = "goto_query" },
      -- filter/sort the displayed query with a WHERE / ORDER BY box
      { key = "gf", mode = "n", action = "filter" },
      -- cycle only through open scratchpads
      {
        key = "[b",
        mode = "n",
        action = function()
          require("dbee.api.ui").editor_do_action("prev_note")
        end,
        opts = { desc = "Previous scratchpad" },
      },
      {
        key = "]b",
        mode = "n",
        action = function()
          require("dbee.api.ui").editor_do_action("next_note")
        end,
        opts = { desc = "Next scratchpad" },
      },
      -- move between words without leaving the current result row
      { key = "w", mode = "n", action = "word_next" },
      { key = "b", mode = "n", action = "word_prev" },
      { key = "w", mode = "x", action = "word_next" },
      { key = "b", mode = "x", action = "word_prev" },
      { key = "W", mode = "n", action = "big_word_next" },
      { key = "B", mode = "n", action = "big_word_prev" },
      { key = "W", mode = "x", action = "big_word_next" },
      { key = "B", mode = "x", action = "big_word_prev" },
      -- next/previous page
      { key = "L", mode = "", action = "page_next" },
      { key = "H", mode = "", action = "page_prev" },
      { key = "E", mode = "", action = "page_last" },
      { key = "F", mode = "", action = "page_first" },
      -- inspect the current row in a JSON split
      { key = ">", mode = "n", action = "show_current_json" },
      { key = ">", mode = "x", action = "show_current_cell_json" },
      -- yank rows as csv/json
      { key = "yaj", mode = "n", action = "yank_current_json" },
      { key = "yaj", mode = "v", action = "yank_selection_json" },
      { key = "yaJ", mode = "", action = "yank_all_json" },
      { key = "yac", mode = "n", action = "yank_current_csv" },
      { key = "yac", mode = "v", action = "yank_selection_csv" },
      { key = "yaC", mode = "", action = "yank_all_csv" },

      -- cancel current call execution
      { key = "<C-c>", mode = "", action = "cancel_call" },
    },
  },

  -- editor window config
  editor = {
    -- see drawer comment.
    window_options = {},
    buffer_options = {},

    -- SQL source and column suggestions from cached connection metadata.
    -- Use <C-Space> or <C-x><C-o> to request suggestions manually.
    completion = { enabled = true, auto = true, delay = 100 },

    -- also map K to the table DDL hover in ordinary SQL files (scratchpads use `mappings`).
    hover_sql_files = true,

    -- directory where to store the scratchpads.
    --directory = "path/to/scratchpad/dir",

    -- mappings for the buffer
    mappings = {
      { key = "<C-Space>", mode = "i", action = "complete", opts = { desc = "Complete SQL" } },
      { key = "<C-S-m>", mode = { "n", "i" }, action = "expand_star", opts = { desc = "Expand SQL *" } },
      -- show the DDL of the table (or table alias) under the cursor in a hover
      { key = "K", mode = "n", action = "show_ddl", opts = { desc = "Show table DDL" } },
      -- cycle only through open scratchpads
      { key = "[b", mode = "n", action = "prev_note", opts = { desc = "Previous scratchpad" } },
      { key = "]b", mode = "n", action = "next_note", opts = { desc = "Next scratchpad" } },
      -- run what's currently selected on the active connection
      { key = "BB", mode = "v", action = "run_selection" },
      -- run the whole file on the active connection
      { key = "BB", mode = "n", action = "run_file" },
      -- run what's under the cursor to the next newline
      { key = "<CR>", mode = "n", action = "run_under_cursor" },
    },
  },

  -- call log window config
  call_log = {
    -- see drawer comment.
    window_options = {},
    buffer_options = {},

    -- mappings for the buffer
    mappings = {
      -- show all query history keybindings in a popup
      { key = "?", mode = "n", action = "show_help" },
      -- cycle only through open scratchpads
      {
        key = "[b",
        mode = "n",
        action = function()
          require("dbee.api.ui").editor_do_action("prev_note")
        end,
        opts = { desc = "Previous scratchpad" },
      },
      {
        key = "]b",
        mode = "n",
        action = function()
          require("dbee.api.ui").editor_do_action("next_note")
        end,
        opts = { desc = "Next scratchpad" },
      },
      -- show the result of the currently selected call record
      { key = "<CR>", mode = "", action = "show_result" },
      -- copy the entire query of the currently selected call record
      { key = "yy", mode = "n", action = "yank_query" },
      -- append the selected query to its connection's scratchpad and focus the editor
      { key = ">", mode = "n", action = "edit_query" },
      -- go to the selected query in its connection's scratchpad
      { key = "gd", mode = "n", action = "goto_query" },
      -- cancel the currently selected call (if its still executing)
      { key = "<C-c>", mode = "", action = "cancel_call" },
    },

    -- candies (icons and highlights)
    disable_candies = false,
    candies = {
      -- all of these represent call states
      unknown = {
        icon = "", -- this or first letters of state
        icon_highlight = "NonText", -- highlight of the state
        text_highlight = "", -- highlight of the rest of the line
      },
      executing = {
        icon = "󰑐",
        icon_highlight = "Constant",
        text_highlight = "Constant",
      },
      executing_failed = {
        icon = "󰑐",
        icon_highlight = "Error",
        text_highlight = "",
      },
      retrieving = {
        icon = "",
        icon_highlight = "String",
        text_highlight = "String",
      },
      retrieving_failed = {
        icon = "",
        icon_highlight = "Error",
        text_highlight = "",
      },
      archived = {
        icon = "",
        icon_highlight = "Title",
        text_highlight = "",
      },
      archive_failed = {
        icon = "",
        icon_highlight = "Error",
        text_highlight = "",
      },
      canceled = {
        icon = "",
        icon_highlight = "Error",
        text_highlight = "",
      },
    },
  },

  -- window layout
  window_layout = require("dbee.layouts").Default:new(),
}
-- DOCGEN_END

-- Validates provided input config
---@package
---@param cfg Config
function config.validate(cfg)
  vim.validate {
    sources = { cfg.sources, "table" },
    extra_helpers = { cfg.extra_helpers, "table" },
    float_options = { cfg.float_options, "table" },

    drawer_disable_candies = { cfg.drawer.disable_candies, "boolean" },
    drawer_disable_help = { cfg.drawer.disable_help, "boolean" },
    drawer_candies = { cfg.drawer.candies, "table" },
    drawer_mappings = { cfg.drawer.mappings, "table" },
    result_page_size = { cfg.result.page_size, "number" },
    result_pin_header = { cfg.result.pin_header, "boolean" },
    result_progress = { cfg.result.progress, "table" },
    result_mappings = { cfg.result.mappings, "table" },
    editor_mappings = { cfg.editor.mappings, "table" },
    editor_hover_sql_files = { cfg.editor.hover_sql_files, "boolean" },
    editor_completion = { cfg.editor.completion, "table" },
    editor_completion_enabled = { cfg.editor.completion.enabled, "boolean" },
    editor_completion_auto = { cfg.editor.completion.auto, "boolean" },
    editor_completion_delay = {
      cfg.editor.completion.delay,
      function(delay)
        return type(delay) == "number" and delay >= 0 and delay % 1 == 0
      end,
      "a non-negative integer",
    },
    call_log_mappings = { cfg.call_log.mappings, "table" },

    window_layout = { cfg.window_layout, "table" },
    window_layout_open = { cfg.window_layout.open, "function" },
    window_layout_is_open = { cfg.window_layout.is_open, "function" },
    window_layout_close = { cfg.window_layout.close, "function" },
  }
end

-- Merges changes from config on top of default config.
-- Keys settings provided via arguments take precedence.
---@package
---@param changes? Config
---@return Config
function config.merge_with_default(changes)
  changes = changes or {}

  -- merge basic settings
  ---@type Config
  local merged = vim.tbl_deep_extend("force", config.default, changes)

  -- classes need some extra love (frustrating, I know)
  if changes.sources and #changes.sources > 0 then
    merged.sources = changes.sources
  end
  if changes.window_layout then
    merged.window_layout = changes.window_layout
  end

  return merged
end

return config
