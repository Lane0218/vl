# Rex workspace restore

On a Rex Server that supports OSC 7577, VL can reopen the current workspace in the same pane after the server restarts. VL restores saved tabs, the selected sidebar view, and file positions, using saved preferences and default startup options.

Add this rule to your Rex `init.lua` to allow workspaces under your home directory. For projects stored elsewhere, use their parent directory in place of `~`.

```lua
rex.set("resume.trust.vl", {
  command = { "vl", rex.match.under("~") },
})
```

Make sure `vl` is on your shell's `PATH`, then run `rex config reload`. [Rex resume rules](https://www.superlogical.com/rex/docs/customize/resume-rules#adding-a-rule)
