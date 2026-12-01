@AGENTS.md

## Change review

A change review is a review of one change: a pull request, a commit, or a
diff.

A change includes its commit messages. Check each commit message against the
rules for commit messages in `CODING_STANDARDS.md` and in the
`git-commit-message` and `go-benchmarks` skills.

If a commit message breaks a rule, tell the author to write commit messages
with the `git-commit-message` skill in
`.claude/skills/git-commit-message/SKILL.md`.

Report only the defects that the change adds or makes worse. Do not report
defects that existed before the change.

Report only problems. Do not list the checks that pass. If earlier reviews of
the same pull request found problems, state which of those problems the
author fixed after the previous review. Do not describe how you made the
review. For example, do not list your steps. Do not list steps that you did
not do.

Write the report in ASD-STE100. Use the `asd-ste100` skill to check it.

The steps in "Before each commit" in `AGENTS.md` are for the author of a
change. Do not do them in a review, and do not report them.

## Code audit

A code audit is a search for defects in the codebase, a subsystem, or one
concern such as security. It is not a review of one change.

Before you report a defect, search the open issues. If an issue covers the
defect, give the issue number. Do not describe the defect again.

Report only problems. Do not list the checks that pass. Do not describe how
you made the audit. For example, do not list your steps. Do not list steps that
you did not do.

Write the report in ASD-STE100. Use the `asd-ste100` skill to check it.
