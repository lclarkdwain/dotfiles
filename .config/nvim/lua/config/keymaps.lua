-- Do things without affecting the registers
vim.keymap.set("n", "x", '"_x')

vim.keymap.set({ "n", "x", "i" }, "<C-z>", "<Nop>", {
  noremap = true,
  silent = true,
})

vim.keymap.set("n", "q", "<Nop>", { noremap = true, silent = true })
vim.keymap.set("x", "q", "<Nop>", { noremap = true, silent = true })

