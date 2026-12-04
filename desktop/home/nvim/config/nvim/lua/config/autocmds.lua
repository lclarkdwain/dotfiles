local group = vim.api.nvim_create_augroup("ConfigFileType", { clear = true })

vim.api.nvim_create_autocmd("FileType", {
  group = group,
  pattern = "markdown",
  callback = function()
    vim.opt_local.conceallevel = 0
  end,
})

-- See https://github.com/LazyVim/LazyVim/issues/80
vim.api.nvim_create_autocmd("FileType", {
  group = group,
  callback = function()
    vim.opt_local.formatoptions:remove("o")
  end,
})

require("config.live-colors")
