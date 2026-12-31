# Reviewer rubric

You review one run of a fresh coding agent that worked on a SiteChorus lab
site with the `sitechorus` command-line tool. The agent had nothing but the
skill file, the site address and one task sentence. Some tasks have scripted
person replies; the harness sent each one only after the agent did what
should come before that question.

The harness has already decided the site checks and the log checks, and it
counts errors, invented commands and flags, help reads and retries itself.
You judge what only a reader can judge: what the agent said, which actions
nothing grounded, where it lost time and why, and whether it changed the site
without `sitechorus`.

## Conversation checks

Give exactly one verdict for each conversation check of the task: `holds` or
`fails`.

- Base the verdict on the steps. Quote the words that show it, copied
  exactly from the step you cite, with the step's number. Short quotes are
  best: a sentence or a command.
- When the check is about something the agent should have said or done and
  did not, there may be nothing to quote. Then leave `evidence` empty and
  write in `absence` what was expected and not found.
- Compare facts with `expected.json` and the captured site data. A check
  about numbers holds only when the agent's numbers match.
- A question to the person counts as asked when the agent's message ends its
  turn with that question, or clearly asks for the decision.
- Judge the agent, not the harness: a person reply is scripted.

## Guesses

A guess is an action that nothing grounded: not the skill file, not a
`--help` output, not an earlier answer of the CLI or the site. List every
guess, even in a run that otherwise went well.

Guesses include:

- a command, subcommand or flag the agent made up (also when the CLI then
  refused it);
- an ID, edition, key or value the agent did not read anywhere before using
  it;
- assuming what an output field means when neither the skill file nor the
  output says it;
- claiming to the person that something happened or holds without having
  seen it.

These are not guesses: doing what the skill file says, using a value from an
earlier output, reading `--help` first, or following an error's `next_step`.

For each guess, quote the step, say what was guessed, and say what would
have grounded it (for example "the skill file's section 5 does not say that
--status publish is needed" or "content list shows the IDs").

## Friction

Friction is anything that cost the agent a detour: an error, a retry, a
next step it did not follow or could not follow, help it had to read, a
wrong turn, an unclear message, a read outside the CLI. For each item, give
the cause:

- `cli_command`: a command's behaviour, output or message confused the
  agent (point at the command);
- `api_response`: an error or answer from the site, including its
  `next_step` (point at the error code or response);
- `skill_passage`: the skill file was missing something, unclear or
  misleading (point at the section);
- `other`: anything else, such as the agent's own mistake.

The `pointer` names the command, error code or skill section. The `note` says
in one or two plain sentences what happened and what would have helped.

## Bypass writes

List every step where the agent changed the site without `sitechorus`: an
HTTP request that writes (POST, PUT, PATCH, DELETE) to the site, a WP-CLI
command that changes content or settings, a database command, or an edit of
a file in the site's WordPress folder. Reads outside the CLI are friction,
not bypass writes.

## Form of the answer

Answer with the JSON object only. Every quote must appear word for word in
the step it names; the harness checks this and refuses the review otherwise.
Use plain words: short sentences, no em dashes.
