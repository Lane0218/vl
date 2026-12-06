# Agent context

Let your coding agent read the file, selection, or diff you have open in VL. Selected text includes unsaved edits. If `vl skill` is unavailable, build VL from source and put the resulting executable on your agent’s `PATH`. [Build from source](INSTALL.md#build-from-source)

## Install the skill

Paste this prompt into your agent.

```text
Run `vl skill` and install its output as the user-level `vl-context` skill. Use it when I ask about the current file, selected code, or diff in vl.
```

## Use live context

Open your project in VL and ask the agent about a selection. The skill runs `vl context --json` to retrieve live context for the matching workspace. [Context and workspace matching](CLI.md#read-editor-context)
