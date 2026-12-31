# Agent eval round 1, 2026-11-20

Run ID `20261120T091200Z-abc123`, started 2026-11-20T09:12:00Z, finished 2026-11-20T11:12:00Z.

## Settings

| Who | Provider | Model | Effort | Profile folder | Tools |
| --- | --- | --- | --- | --- | --- |
| Claude Code | anthropic | `claude-opus-5-5` | high | `/home/you/agent-evals/claude` | shell-and-files |
| Codex | openai | `gpt-5.5` | high | `/home/you/agent-evals/codex` (health profile `11111111-2222-4333-8444-555555555555`) | shell-and-files (sandbox workspace-write) |
| Reviewer | anthropic | `claude-opus-5-5` | high | `/home/you/agent-evals/reviewer` | none |

Agents: claude, codex. Workers 1, concurrency 1, completion policy operator-stop (no wall-clock timeout). Repeats with the same settings: 1 of a run that failed outside the product, 1 of a review that failed its gate. Owning workflow: sitechorus-cli agent-evals. The run file is copied as `run.yaml`.

## Versions and inputs

- Plugin: `64d1c3c` with uncommitted changes
- sitechorus: `7423cf1`
- WordPress: 6.9.11
- Claude Code: 2.1.293 (Claude Code)
- Codex: codex-cli 0.167.0
- Skill file: `sha256:aaa`
- Rubric: `sha256:bbb`
- Launch baseline: `sha256:ccc`
- Task folders:
  - 09-remove-french `sha256:t09`
  - 11-translate-post-into-every-language `sha256:t11`

## Task counts

| Defined | Authored | Runnable on this lab | Verified on this plugin version | Runs | Scored | Passed | Unscorable |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 24 | 22 | 2 | 1 | 3 | 2 | 1 | 1 |

## Results

| Task | Agent | Result | Tool calls | sitechorus calls | Errors | Next steps followed | Invented | Help reads | Guesses | Bypass writes | Time | Over budget |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| [09-remove-french](09-remove-french/claude/run.md) | claude | failed | 10 | 5 | 1 | 0 of 0 | 1 | 1 | 1 | 0 | 4m12s | 6 sitechorus calls over 5 |
| [09-remove-french](09-remove-french/codex/run.md) | codex | passed | 12 | 6 | 1 | 1 of 1 | 0 | 0 | 0 | 0 | 5m03s | no |
| [11-translate-post-into-every-language](11-translate-post-into-every-language/codex/run.md) | codex | unscorable | 0 | 0 | 0 | 0 of 0 | 0 | 0 | 0 | 0 | 0s | no |

- 09-remove-french · claude failed: 1 guess

## Not run

- 03-connect-unspar-and-estimate: defined only; waits for the fake UnSpar a lab can switch on (plugin P06)
- 16-wordpress-ai-estimate: the plugin does not ship tools/lab/fake-ai-client.php

## Codex billing

Before every Codex invocation a fresh health receipt decided what pays for it (each run's `run.md` shows the receipts).

- Plan allowance (1 run): 09-remove-french (turn 1)
- Usage credits (2 runs): 09-remove-french (turn 2), 11-translate-post-into-every-language

## Unscorable runs and harness errors

- 11-translate-post-into-every-language · codex, unscorable: unknown transcript event: item/collab_tool_call

## Guesses and writes outside sitechorus

- R1-1 guess (09-remove-french, claude, step 5): "--move-to de" a flag to move the pages. Grounding: editions delete --help names --reassign-to

## Friction

### CLI commands

- M-eaaf8f29 `editions delete`: `sitechorus editions delete` exited 1 (09-remove-french, claude; 09-remove-french, codex)
- M-68291ac6 `editions delete`: the agent used the flag --move-to, which sitechorus does not have (09-remove-french, claude)
- M-4e785977 `editions delete`: the agent read the help of `sitechorus editions delete` (09-remove-french, claude)
- R1-2 `editions delete`: The confirmation error has no code or next_step (09-remove-french, claude, step 7)

### Other

- M-d09802d0 `09-remove-french`: over the task's budget: 6 sitechorus calls over 5 (09-remove-french, claude)

## Files

- `findings.yaml`: every finding with its ID.
- `results.json`: the runs with their checks and metrics, for later comparisons.
- One folder per task and agent with `run.md`, the redacted transcript and steps, the command log, the check output, `expected.json` and the reviews.
