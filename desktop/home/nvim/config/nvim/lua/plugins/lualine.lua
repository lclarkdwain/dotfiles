return {
  "nvim-lualine/lualine.nvim",
  opts = function(_, opts)
    local od = require("config.colors-overdrive")
    local colors = {
      blue = od.ui.accent,
      green = od.base0B,
      violet = od.base0E,
      yellow = od.ui.warn,
      red = od.base08,
      cream = od.ui.fg,
      black = od.ui.bg,
      grey = od.ui.selection,
      dark = od.ui.surface,
    }

    local gruv_material = {
      normal = {
        a = { bg = colors.dark, fg = colors.cream, gui = "bold" },
        b = { bg = colors.grey, fg = colors.cream, gui = "bold" },
        c = { bg = colors.blue, fg = colors.black, gui = "bold" },
      },
      insert = {
        a = { bg = colors.blue, fg = colors.black, gui = "bold" },
        c = { bg = colors.violet, fg = colors.black, gui = "bold" },
      },
      visual = {
        a = { bg = colors.violet, fg = colors.black, gui = "bold" },
        c = { bg = colors.dark, fg = colors.cream, gui = "bold" },
      },
      command = {
        a = { bg = colors.green, fg = colors.black, gui = "bold" },
        c = { bg = colors.black, fg = colors.cream, gui = "bold" },
      },
      terminal = {
        a = { bg = colors.red, fg = colors.black, gui = "bold" },
        c = { bg = colors.black, fg = colors.cream, gui = "bold" },
      },
      replace = {
        a = { bg = colors.blue, fg = colors.black, gui = "bold" },
        c = { bg = colors.violet, fg = colors.black, gui = "bold" },
      },
      inactive = {
        a = { bg = colors.green, fg = colors.black, gui = "bold" },
        c = { bg = colors.black, fg = colors.cream, gui = "bold" },
      },
    }

    local lazyvim_x = opts.sections.lualine_x
    local custom = {
      options = {
        theme = gruv_material,
        component_separators = { left = "│", right = "│" },
        section_separators = { left = "", right = "" },
      },
      sections = {
        lualine_a = {
          "mode",
        },
        lualine_b = {
          "branch",
          "diff",
          "diagnostics",
          {
            "buffers",
            buffers_color = {
              active = { bg = colors.yellow, fg = colors.black, gui = "bold" },
              inactive = { bg = colors.grey, fg = colors.cream, gui = "italic" },
            },
            symbols = {
              modified = " ●",
              alternate_file = "",
              directory = "",
            },
            mode = 2,
          },
        },
        lualine_c = {
          {
            "filename",
            file_status = true,
            path = 3,
            shorting_target = 0,
          },
        },
        -- LazyVim status components, minus diff; colors dropped so they inherit the readable section fg
        lualine_x = vim.tbl_map(
          function(c)
            c.color = nil
            return c
          end,
          vim.tbl_filter(function(c)
            return c[1] ~= "diff"
          end, lazyvim_x)
        ),
        lualine_y = {
          "searchcount",
          "selectioncount",
          "encoding",
          "filetype",
        },
        lualine_z = {
          "progress",
          "location",
        },
      },
    }

    opts.options = vim.tbl_deep_extend("force", opts.options, custom.options)
    opts.sections = custom.sections
  end,
}
