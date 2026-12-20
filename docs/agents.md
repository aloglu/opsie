# AI agents

The **Agents** page tracks token usage, rate limits, and API spending for AI coding agents installed on the server.

## Supported tools

- **Claude Code** (`~/.claude/projects`) — shown in clay.
- **Codex** (`~/.codex/sessions`) — shown in white/grey.
- **Antigravity** (`~/.gemini/antigravity-cli`, `~/.gemini/antigravity`, and T3 Code's Antigravity provider directory) — shown in blue.
- **OpenRouter** (optional API keys) — shown in indigo.

## Page layout

- **7-day charts:** Daily usage bars for Claude Code, Codex, and Antigravity. If one of those three is not present, OpenRouter spending takes its slot.
- **Limits:** Side-by-side 5-hour and weekly quota usage for each agent, with reset times. Bars turn amber at 70% and red at 90%.
- **This week:** Weekly token totals and the most recently used model per agent. Open an agent to break tokens down by input, output, cached, and model.
- **Money:** Monthly spending and remaining balance for each configured OpenRouter key, plus the combined monthly total. Open a key for today's and this week's spend, account credits, renaming, or removal.

## How data is read

- **Local only for tokens:** opsie reads session log files directly from your home directory and never sends token counts or prompts anywhere.
- **Lazy and incremental:** Agent logs are scanned only when you open the **Agents** page (or the phone menu), keeping normal dashboard startup fast and memory usage low. opsie caches file offsets, totals, timestamps, models, and limits in `~/.local/state/opsie/agents.cache` so only newly appended lines are read on subsequent visits. No conversation text is stored in the cache.
- **Codex limits:** Read locally from Codex session logs as of its last run.
- **Antigravity limits:** Read by running `agy usage --json` at most once every 5 minutes while Agents is open. opsie does not read Antigravity OAuth tokens directly.
- **Claude plan limits (opt-in):** Off by default. Enable **Claude plan limits** in **Settings → Agents** (`[agents] claude_limits = true`) to let opsie read Claude Code's login in `~/.claude` and query `api.anthropic.com` at most once every 5 minutes while Agents is open. The login file is read-only and never modified or sent elsewhere. This uses an undocumented Anthropic endpoint; if it stops responding, all other agent stats continue working.

## OpenRouter keys and spending alerts

Add one or more OpenRouter API keys from **Agents → Money** or **Settings → Agents** (stored in `config.toml`). Keys are sent only to OpenRouter, at most once every 5 minutes while Agents is open.

opsie warns on **Overview**—and sends alerts if [background checks](background-checks.md) are enabled (checked every 15 minutes)—when:

- Less than `10%` of a key's limit or account credit remains (configurable via `low_percent`).
- A key has no remaining credit.
- OpenRouter rejects a key.

Disable background spending checks in **Settings → Agents → Spending alerts** (`[agents] check = false`). When disabled, opsie queries OpenRouter only while the Agents page is open.
