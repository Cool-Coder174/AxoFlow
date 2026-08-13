# AxoFlow — Post-MVP Feature Roadmap

This document tracks features **explicitly deferred beyond the MVP**. The
MVP scope is: repository scan → deterministic plan → human approval →
Cursor Agent execution, exposed through the CLI and TUI (see the
[README](./README.md)).

Everything listed below requires either API credentials, additional
running services, external accounts, or additional adapter contracts —
none of which the MVP depends on. When these phases land they must:

1. Route every user action through `internal/workflow.Service` (no
   private planner/runner combinations).
2. Preserve the approval invariants: digest binding, git snapshot
   binding, single active run per plan, and target-path safety.
3. Add typed transitions in `models.PlanStatus.CanTransitionTo` /
   `RunStatus` — never mutate status fields directly.

---

## Phase 1: Local LLM (Ollama)

**Dependency**: Ollama running at `localhost:11434`

| Task | Status | Notes |
|------|--------|-------|
| Install Ollama and pull a model | pending | `ollama pull qwen2.5-coder:7b` |
| Validate streaming output renders per-chunk in TUI | pending | Uses NDJSON streaming, chain-read pattern |
| Test model switching via chat (`use ollama with codellama`) | pending | |
| Verify fallback when Ollama is stopped mid-stream | pending | Should show partial + error |
| Benchmark latency for local inference in TUI | pending | |
| Test LLM-backed planner with `llm_preferred` strategy | pending | Set `planner_strategy: llm_preferred` in config |
| Validate system prompt with full repo context | pending | Scan workspace first, then chat |

### Setup

```bash
# Install Ollama (macOS/Linux)
curl -fsSL https://ollama.com/install.sh | sh

# Pull a model
ollama pull qwen2.5-coder:7b

# AxoFlow auto-detects Ollama at localhost:11434
```

---

## Phase 2: Anthropic Claude

**Dependency**: `ANTHROPIC_API_KEY` environment variable

| Task | Status | Notes |
|------|--------|-------|
| Set API key and verify provider shows as ready | pending | Check Settings view (`;`) |
| Test chat with Claude Sonnet | pending | `use anthropic` in chat |
| Validate SSE streaming (content_block_delta events) | pending | |
| Test model selection (opus, sonnet, haiku) | pending | |
| Verify API error handling (rate limits, auth errors) | pending | Should show error in chat, not crash |
| Test with large repo context in system prompt | pending | |
| Validate token usage reporting | pending | |

### Setup

```bash
export ANTHROPIC_API_KEY="sk-ant-..."
```

---

## Phase 3: OpenAI

**Dependency**: `OPENAI_API_KEY` environment variable

| Task | Status | Notes |
|------|--------|-------|
| Set API key and verify provider shows as ready | pending | |
| Test chat with GPT-4o | pending | `use openai` in chat |
| Validate SSE streaming (`data: [DONE]` termination) | pending | |
| Test model selection (gpt-4o, gpt-4o-mini, o3-mini) | pending | |
| Verify API error handling | pending | |
| Test with o3-mini reasoning model | pending | May have different streaming behavior |

### Setup

```bash
export OPENAI_API_KEY="sk-..."
```

---

## Phase 4: Google Gemini

**Dependency**: `GEMINI_API_KEY` or `GOOGLE_API_KEY` environment variable

| Task | Status | Notes |
|------|--------|-------|
| Set API key and verify provider shows as ready | pending | |
| Test chat with Gemini 2.5 Pro | pending | `use gemini` in chat |
| Validate SSE streaming (streamGenerateContent) | pending | |
| Test model selection (2.5-pro, 2.5-flash, 2.0-flash) | pending | |
| Verify systemInstruction field is sent correctly | pending | |
| Test with large context window | pending | Gemini supports very large contexts |

### Setup

```bash
export GEMINI_API_KEY="AI..."
```

---

## Phase 5: Grok / xAI

**Dependency**: `GROK_API_KEY` or `XAI_API_KEY` environment variable

| Task | Status | Notes |
|------|--------|-------|
| Set API key and verify provider shows as ready | pending | |
| Test chat with Grok 3 | pending | `use grok` in chat |
| Validate OpenAI-compatible streaming | pending | Uses same SSE format as OpenAI |
| Test model selection (grok-3, grok-3-mini) | pending | |
| Verify endpoint URL is correct | pending | `api.x.ai/v1/chat/completions` |

### Setup

```bash
export GROK_API_KEY="xai-..."
```

---

## Phase 6: LLM-Backed Planning

**Dependency**: Any active LLM provider

| Task | Status | Notes |
|------|--------|-------|
| Set `planner_strategy` to `llm_preferred` in config | pending | |
| Create plan via chat and verify LLM generates steps | pending | |
| Verify JSON plan parsing from LLM response | pending | |
| Test fallback when LLM returns malformed JSON | pending | Should fall back to single-step plan |
| Compare LLM plans vs deterministic plans on same goal | pending | |
| Test `llm_only` strategy without provider (should fall back) | pending | |
| Validate risk notes from LLM planner | pending | |

### Config

```json
{
  "planner_strategy": "llm_preferred"
}
```

---

## Phase 7: Multi-Provider Switching

**Dependency**: 2+ providers with credentials

| Task | Status | Notes |
|------|--------|-------|
| Switch between providers mid-conversation | pending | `use anthropic` then `use openai` |
| Verify conversation history is preserved across switches | pending | |
| Test that system prompt is resent to new provider | pending | |
| Switch via chat command and verify top bar updates | pending | |
| Test Settings view shows correct active provider | pending | |
| Save provider preference to config on switch | pending | |

---

## Phase 8: Adapter Integration Testing

**Dependency**: Cursor CLI, Claude Code, or OpenCode installed

| Task | Status | Notes |
|------|--------|-------|
| Run a plan through Cursor CLI adapter | pending | Requires Cursor IDE |
| Run a plan through Claude Code adapter | pending | Requires Claude Code CLI |
| Run a plan through OpenCode adapter | pending | Requires OpenCode |
| Verify adapter health checks in sidebar | pending | |
| Test adapter recommendation with LLM planner | pending | |

---

## Validation Checklist (All Providers)

For each provider, verify:

- [ ] Provider shows `●` ready in sidebar when key is set
- [ ] Provider shows `○` missing key when key is unset
- [ ] Chat response renders correctly
- [ ] Streaming shows character-by-character output
- [ ] Error messages appear in chat (not crash)
- [ ] Model switching works via chat commands
- [ ] System prompt includes workspace context
- [ ] Long responses scroll correctly in transcript
- [ ] Ctrl+C during streaming cancels gracefully
- [ ] Config persists provider selection on restart
