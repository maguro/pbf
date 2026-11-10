---
name: git-commit-message
description: Generate a Chris Beams–style Git commit message summarizing the agent’s changes.
version: 1.0
---

# Skill: Git Commit Message (Chris Beams style)

## Purpose

After making code changes, produce a **single Git commit message** that summarizes the work, following the guidelines in:
https://cbea.ms/git-commit/

## Inputs

- The staged diff or the full diff of the change.
- The list of files changed.
- Any user intent, task description, or ticket reference already present.

## Output (exact)

Return **only** the commit message text in this structure:

- Subject line (required)
- Blank line
- Body (Procedure step 4 says when it is required)
- Optional footer lines for issue references

## Rules (must follow)

1. Separate subject from body with a blank line.
2. Subject line should be ≤ 50 characters (hard max 72).
3. Capitalize the subject line.
4. Do not end the subject with a period.
5. Use the imperative mood (“Add…”, “Fix…”, “Remove…”). The subject
   must complete “If applied, this commit will <subject>” (cbea.ms rule 5).
6. Wrap body text at 72 characters.
7. Body states the problem the change solves and how the change fixes
   it. Describe the fix by its effect, not by the diff's mechanics.
8. Keep the body short: the problem, then the fix. Use more than one
   paragraph only when the problem and the fix do not fit in one. Add
   a sentence only if a reader would miss something without it.
9. Write the body in ASD-STE100. Use the `asd-ste100` skill to write
   and check it.

## Procedure

1. Identify the single primary purpose of the change.
2. Draft 2–3 candidate subject lines and choose the best.
3. Make the object of the subject verb a part that the diff edits: a
   file, function, type, rule, target, or setting. The verb acts on
   that part, for example “Add”, “Remove”, “Change”, “Move”,
   “Rename”, “Restore”, or “Fix”: “Add the race detector to the test
   target”, not “Run tests with the race detector”. For a bug fix,
   name the fix.
4. Write a body unless the subject alone tells the reader the problem
   and the fix.
5. Add issue references only if explicitly present in context.

## Writing the body (what belongs there)

- The body is not a full description of the change. If a design doc
  covers the change, name the doc. Do not repeat its content.
- State the change's effect and role at an altitude the diff doesn't already
  show. The diff is the _how_; don't re-narrate the mechanics.
- Don't repeat what the code documents itself — a doc comment, README, or
  type. If it already lives in the tree, the body shouldn't echo it.
- Several changes landing in one commit don't each need their own sentence —
  name what ties them together once, rather than explaining each one in
  turn. One unifying sentence beats a roll call of the files touched.
- Context about what the change enables, or where adjacent pieces live, is
  worth one sentence only if a reader would otherwise wonder about it — not
  because it's true. Phrase it as durable architecture ("recovery lives in
  the level runner that calls this"), never as ephemeral bookkeeping (phase /
  PR / ticket numbers, plan-relative "next step") a future reader can't
  resolve.

## Quality checks (regenerate if any fail)

- Subject starts lowercase → fix
- Subject ends with “.” → remove
- Subject is past tense → convert to imperative
- Object of the subject verb is not a part that the diff edits (e.g.
  “Reuse encoders”, “Require two reviewers”) →
  rewrite as “<verb> <part> to <effect>”
- Commit fixes a bug or brings back lost behavior, but the subject
  states that behavior as if it always held (e.g. “Keep X”) → name
  the fix: “Restore X” only if the context shows an earlier commit
  had X; otherwise “Fix …”. Applies to the subject only.
- Subject > 72 chars → shorten
- Body lines > 72 chars → reflow
- Body states the problem but not the fix, or the fix but not the
  problem → add the missing part. The subject alone does not count
  as the fix.
- Body fails an `asd-ste100` check → rewrite
- Body focuses on implementation detail instead of intent → rewrite
- Body restates the diff's mechanics → raise altitude to effect/intent
- Body repeats a fact already in a code/doc comment → cut
- Forward reference points at an ephemeral artifact (phase, PR, ticket) → rephrase as durable architecture, or cut
- Body could be shorter and still orient the reader → cut, even if every sentence is individually true
- Body has a sentence per subject-line component → merge into one sentence naming what ties them together

## Examples

Bug fix ("Keep file order in the decoder output" hides the fix):

Restore file order in the decoder output

Behavior change (in "Reuse zstd encoders across blocks", the object
of the verb is not a part that the diff edits):

Change zstd packer to reuse encoders

Simple:

Fix quorum validation when closing session

With body:

Add typed failures for session open commands

The session open commands threw an exception for each failure. The
caller could not tell an authorization error from an invariant
violation. The commands now return a typed failure for each case.

Multi-part:

Refactor motion numbering input into segmented control

The motion number was one text field. It did not match the UI
specification, and it accepted invalid partial values. The field now
has three parts: the year, the type code, and the sequence number.

## Do not

- Do not output anything except the commit message text
- Do not include diffs or code
- Do not invent ticket numbers or motivations not supported by context
