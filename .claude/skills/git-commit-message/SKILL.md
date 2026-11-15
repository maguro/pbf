---
name: git-commit-message
description: Generate a Chris Beams–style Git commit message that summarizes the agent’s changes.
version: 1.0
---

# Skill: Git Commit Message (Chris Beams style)

## Purpose

After you make code changes, produce a **single Git commit message** that summarizes the work. Follow the guidelines in:
https://cbea.ms/git-commit/

## Inputs

- The staged diff or the full diff of the change.
- The list of the changed files.
- Any user intent, task description, or ticket reference that is already
  present.

## Output (exact)

Return **only** the commit message text in this structure:

- Subject line (required)
- Blank line
- Body (Procedure step 4 says when it is required)
- Optional footer lines for issue references

## Rules (must follow)

1. Separate subject from body with a blank line.
2. The target length of the subject line is 50 characters or fewer.
   The subject line must not be longer than 72 characters.
3. Capitalize the subject line.
4. Do not end the subject with a period.
5. Use the imperative mood (“Add…”, “Fix…”, “Remove…”). The subject
   must complete “If applied, this commit will <subject>” (cbea.ms rule 5).
6. Wrap the body text at 72 characters.
7. The body must first state the problem that the change solves. It
   must then state how the change fixes the problem. Describe the fix
   by its effect, not by the mechanics of the diff.
8. Keep the body short. Limit the body to the problem and the fix. Use
   more than one paragraph only when the problem and the fix do not
   fit in one. Add a sentence only if a reader would miss something
   without it.
9. Write the body in ASD-STE100. Use the `asd-ste100` skill to write
   and check it.

## Procedure

1. Identify the single primary purpose of the change.
2. Draft two or three candidate subject lines. Choose the best one.
3. Make the object of the subject verb a part that the diff edits: a
   file, function, type, rule, target, or setting. The verb acts on
   that part. Examples of such verbs are “Add”, “Remove”, “Change”,
   “Move”, “Rename”, “Restore”, and “Fix”. Write “Add the race detector
   to the test target”, not “Run tests with the race detector”. For a
   bug fix, name the fix.
4. Write a body unless the subject alone tells the reader the problem
   and the fix.
5. Add issue references only if the context explicitly contains them.

## Writing the body (what belongs there)

- The body is not a full description of the change. If a design doc
  covers the change, name the doc. Do not repeat its content.
- State the effect and the role of the change in more general terms than
  the diff shows. The diff shows how the change works. Do not describe the
  mechanics again.
- Do not repeat what the code documents itself in a doc comment, a README,
  or a type. If the repository already contains a fact, do not repeat that
  fact in the body.
- If one commit holds several changes, each change does not need its own
  sentence. Write one sentence that names what links the changes. Do not
  explain each change in turn. One sentence like this is better than a list
  of the changed files.
- Context about what the change makes possible, or about where related code
  is, gets one sentence. Add that sentence only if a reader would wonder
  about it without the sentence. That the sentence is true is not a reason
  to add it. Write the sentence as a fact about the code that stays true,
  for example "recovery lives in the level runner that calls this". Do not
  refer to things that a future reader cannot interpret, such as a phase
  number, a PR number, a ticket number, or a "next step" in a plan.

## Quality checks (regenerate if any fail)

- Subject starts lowercase → fix
- Subject ends with “.” → remove
- Subject is past tense → convert to imperative
- Object of the subject verb is not a part that the diff edits (e.g.
  “Reuse encoders”, “Require two reviewers”) →
  rewrite as “<verb> <part> to <effect>”
- Commit fixes a bug or brings back lost behavior, but the subject
  states that behavior as if it always held (e.g. “Keep X”) → name
  the fix. Use “Restore X” only if the context shows that an earlier
  commit had X. Otherwise, use “Fix …”. This check applies to the
  subject only.
- Subject > 72 chars → shorten
- Body lines > 72 chars → reflow
- Body states the problem but not the fix, or the fix but not the
  problem → add the missing part. The subject alone does not count
  as the fix.
- Body fails an `asd-ste100` check → rewrite
- Body focuses on implementation detail instead of intent → rewrite
- Body restates the mechanics of the diff → describe the effect or the
  intent instead
- Body repeats a fact that is already in a code comment or a doc comment →
  cut
- Body refers forward to something temporary, such as a phase, a PR, or a
  ticket → state it as a fact about the code that stays true, or cut it
- Body could be shorter and still give the reader what the reader needs →
  cut, even if each sentence is true
- Body has one sentence for each part of the subject line → merge them into
  one sentence that names what the parts have in common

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
- Do not invent ticket numbers or motivations that the context does not
  support
