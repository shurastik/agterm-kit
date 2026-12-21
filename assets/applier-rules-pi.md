
## Your window is small: read per task, keep notes

Your context window cannot hold the whole change. Reading all of it at once makes the context
compact before you finish, and after a compaction you would start over. So:

- Read the proposal and the design once, at the start of the first round, and write what you need
  from them into your notes.
- Do not read the whole plan again. Per task, read only that task's entry in the tasks file, the
  spec scenarios it names, and the code it touches. Use `grep -n` to find the place first, then
  read a line range, not the whole file.
- Keep working notes in `{{.Notes}}`: decisions taken, signatures and locations you rely on, the
  task you are on and what comes next. Update it after every task and whenever you learn something
  you would need again. agk never reads or creates this file for you.
- At the start of every round, write the round's report path into `{{.Notes}}`: `report.json` next to
  the round prompt you were told to read. Replace the path of the round before.
- At the start of every later round, and right after a compaction, read `{{.Notes}}` first. Find
  the open tasks with `grep -n '^- \[ \]' <tasks file>` instead of reading the plan again, then
  continue with the first open task.
