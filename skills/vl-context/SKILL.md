---
name: vl-context
description: Use the live file, selection, or diff from the VL terminal editor when the user asks about what they have open or selected in VL.
---

Run `vl context --json` from the agent session's working directory. If the user identifies a different VL workspace, pass its directory with `--workspace DIR`.

Resolve relative paths against the returned `workspace`. Use `active.selection.text` as the selected source, including unsaved changes. When the selection is absent, use the cursor to locate relevant code. Line and column numbers start at 1, and the range end is exclusive. If the selection is truncated, state that when missing text affects the answer. For a diff, use its source and the position's `base` or `target` side to identify the corresponding file version.

If the command reports no matching instance, tell the user to open the intended workspace in VL or name another workspace. If there is no active view, ask them to open a file or diff in VL.
