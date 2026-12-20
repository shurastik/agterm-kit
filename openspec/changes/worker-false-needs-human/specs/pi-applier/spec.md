## MODIFIED Requirements

### Requirement: pi applier keeps working notes
The rules of a pi applier run SHALL name the notes file `<run>/notes.md` by its absolute path. They SHALL tell pi to record there what it needs to keep across compactions: decisions taken, signatures and locations it relies on, the task it is on, and the current round's report path, written at the start of every round from the round prompt it was told to read. After a compaction pi SHALL be told to read the notes and find the open tasks with a search of the tasks file, not to read the plan again. agk SHALL neither create the file nor read it.

#### Scenario: Notes path in the rules
- **GIVEN** a pi applier run in directory D
- **WHEN** `agk apply start` writes the run's rules
- **THEN** the rules name `D/notes.md` as the notes file and tell pi to read it after a compaction instead of the plan

#### Scenario: Report path kept in the notes
- **GIVEN** a pi applier run in directory D
- **WHEN** `agk apply start` writes the run's rules
- **THEN** the rules tell pi to write the current round's report path into `D/notes.md` at the start of every round

#### Scenario: Other harnesses keep their rules
- **GIVEN** a claude or codex applier run
- **WHEN** its rules are written or put into its prompt
- **THEN** they are the common applier rules alone and name no notes file
