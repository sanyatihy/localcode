# Claude Code — working, and unlike the other three

Claude Code is the only candidate that speaks the **Anthropic Messages** API rather than
OpenAI chat-completions, and the only one configured entirely through environment
variables: [`claude-code.env`](claude-code.env) is its provider block, and every variable
in it comes from Claude Code's own documentation read against 2.1.233.

    set -a; . harness/claude-code/claude-code.env; set +a
    claude -p "…" --tools Bash,Edit,Read,Write

## Which of the two flows you want

**Working in another repository: use `localcode claude`** (0072), which is this configuration
installed. It starts the server, reads the window off it, and changes none of your settings — see [the README](../../README.md#coding-against-the-local-model).

**In this checkout the file above can be sourced**, which is the flow the rest of this page
describes and the one 0008 measured.

## It needs the server configured for it

Serve **[`config/agent.env`](../../config/agent.env), not `config/tuned.env`**, for the
extension and terminal flows this page describes. `localcode` also starts
`config/agent.env` by default. The optional
[`config/driver-mtp-32k.env`](../../config/driver-mtp-32k.env) uses the same served defaults
at 32,768 with the model's own MTP head and requires a build carrying that head.
Two things `agent.env` does are not optional: it serves sampling and the thinking toggle as defaults, because this
client sends neither; and it names the chat-template override, because Qwen3.8's own template
raises on the mid-conversation system message this client sends on every request.
[Claude Code against the local endpoint](../../docs/TECH.md#claude-code-against-the-local-endpoint)
has the measurements and the failure modes.

## `--tools` is the whole story

Restricted to four coding tools it is the cheapest harness measured; on its defaults it is
the most expensive. The `CLAUDE_CODE_DISABLE_*` variables move the total by 7% and remove
no tool from the request. See the table in [../README.md](../README.md).

Measured on one question, one model and one server: **462 s in the extension against 45 s in
a terminal.** The extension has no equivalent of `--tools`, so that gap is not closable from
the client side.

## Driving it from the editor

The extension does not read the env file — it spawns its own process. What it does read is
`env` in the project-scoped `.claude/settings.local.json` of the directory it was opened
on, so that is where the configuration goes:

    scripts/claude-code-settings.sh          # writes .claude/settings.local.json here

Generated from [`claude-code.env`](claude-code.env) rather than copied, because two forms
of one configuration drift. The file stays untracked: committed, it would route every
session anybody opens on this repository at a 27B model on loopback.

**Scope is the whole point.** These variables must not go in user settings or
`~/.claude/settings.json` — from there they would redirect every Claude Code session on the
machine, including whatever else the editor is open on. Project scope is keyed by the
directory, so only sessions started in this checkout are affected.

VS Code's own `claudeCode.environmentVariables` is what the general instructions name, and
in a workspace `.vscode/settings.json` it does **not** take: an extension session opened on
this checkout with it set kept using the hosted backend and the local server saw no
request. Only the user-settings form of it works, which is the scope this must not use.

Confirmed by running the CLI in a checkout with **no environment set at all** — the session
answered and the request arrived at the local server, so the settings file supplied both
the endpoint and the credential.

## It is offline, and the env file is what makes it so

`ANTHROPIC_BASE_URL` routes every model call, so no prompt reaches a hosted model. It does not
route OAuth refresh, feature-flag fetches, the fast-mode check or WebFetch's domain-safety
preflight, which is why [`claude-code.env`](claude-code.env) sets
`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`.

With that set the flow is offline in the strong sense, measured rather than argued, and scoped
to token authentication — see
[Nothing displaces Claude Code](../../docs/TECH.md#nothing-displaces-claude-code-and-the-two-axes-disagree).
