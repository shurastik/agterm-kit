Implement the pending tasks of the OpenSpec change `{{.Change}}`. The change name is resolved;
never re-select it.

1. Get the instructions:
   ```bash
   openspec instructions apply --change {{.Change}} --json
   ```
   It returns `contextFiles` (artifact id to file paths), progress, and the task list with status.
2. Your context window is small: do not read every context file. Read the proposal and the design
   once, then write what you need from them into your notes file, `{{.Notes}}`. Per task read only
   that task's entry in the tasks file, the spec scenarios it names and the code it touches. Use the
   paths the CLI returned. After a compaction, read your notes and find the open tasks with
   `grep -n '^- \[ \]'` on the tasks file instead of reading the plan again.
3. Work through the pending tasks in order. For each one: implement it test first, run the gates
   `AGENTS.md` names for what you touched, then flip its checkbox in the tasks file (`- [ ]` to
   `- [x]`) right away. The tasks file is the durable progress record. Update `{{.Notes}}` as you go.
4. Stop when the tasks run out or the moment you hit a blocker.

When you stop, write the round report to:

{{.Report}}
