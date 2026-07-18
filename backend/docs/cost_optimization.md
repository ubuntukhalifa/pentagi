# LLM Cost & Token Optimization

PentAGI drives autonomous flows through many LLM iterations (up to
`MAX_GENERAL_AGENT_TOOL_CALLS`, default 100, per general agent). On every iteration the
**entire conversation chain plus the system prompt is re-sent** to the model, so token
spend is dominated by three things:

1. **Context size** — how large the resent chain is each turn.
2. **Model tier per role** — which model each of the 13 agent roles uses.
3. **Prompt caching** — whether repeated prefixes are billed as cheap cached reads
   instead of full-price input.

This guide describes how to measure spend and which knobs to turn. Almost everything
here is environment-driven — the shipped defaults are intentionally conservative and are
**not** changed by this guide. Measure first, tune second, re-measure.

## 1. Measure (baseline)

Cost and token accounting already exists end-to-end: per-call usage (including cached
tokens) is computed in `pkg/providers/pconfig/config.go` (`CallUsage.UpdateCost`) and
emitted to Langfuse per call in `pkg/providers/provider/wrapper.go`, tagged by model and
role.

Bring up the Langfuse stack and run one representative flow to capture a baseline:

```bash
docker compose -f docker-compose.yml -f docker-compose-langfuse.yml up -d
```

From the Langfuse dashboard, record per-role **input/output tokens**, **cache-read
ratio**, and **cost**. Re-run the same flow after each change below and compare against
this baseline — both for cost and for whether the flow still completes correctly (the
quality gate).

## 2. Prompt caching (biggest low-risk win)

Cached input tokens are billed at ~10% of full price. Caching is already enabled where
the provider supports it; the knobs below control it.

| Provider | Status |
|---|---|
| Anthropic | Enabled (tools + system + messages cached). TTL configurable, see below. |
| Bedrock (Claude-4.x) | Automatic caching enabled; applies only to `claude-opus-4* / sonnet-4* / haiku-4*` model IDs. |
| OpenAI | Server-side automatic caching — nothing to configure. |
| Gemini | Not supported by the provider fork. |

### `ANTHROPIC_CACHE_TTL` (`5m` | `1h`, default `5m`)

Anthropic cache entries expire after the TTL. For long-running flows where more than
5 minutes can elapse between calls that hit the same prefix, the entry expires and the
prefix is re-billed at full write cost. Set `ANTHROPIC_CACHE_TTL=1h` for such flows.
Only `5m` and `1h` are valid; any other value falls back to `5m`.

## 3. Context size (primary token dial)

The chain summarizer compresses the conversation each iteration. Lowering its byte
budgets shrinks the resent context, at the cost of more (cheap, cached, `simple`-model)
summarization calls and heavier history compression. Tune against the quality gate.

| Env var | Default | Effect |
|---|---|---|
| `SUMMARIZER_LAST_SEC_BYTES` | 51200 | Bytes of the most-recent section kept verbatim. |
| `SUMMARIZER_MAX_BP_BYTES` | 16384 | Per body-pair section cap. |
| `SUMMARIZER_MAX_QA_BYTES` | 65536 | Total Q/A budget. |
| `SUMMARIZER_MAX_QA_SECTIONS` | 10 | Max Q/A sections retained. |
| `ASSISTANT_SUMMARIZER_*` | (see `.env.example`) | Same dials for assistant mode. |

### Tool-result bounding

Raw tool output is appended to the chain in full and, if oversized, only shrinks on the
*next* summarization pass — a large-but-under-budget result is otherwise re-sent verbatim
for the rest of the run. Two knobs bound it at append time:

| Env var | Default | Effect |
|---|---|---|
| `TOOL_RESULT_MAX_BYTES` | `0` (off) | Cap on a single tool result before it is appended. Keep generous (e.g. `24576`–`32768`) so typical output is untouched. |
| `TOOL_RESULT_SUMMARIZE` | `false` | When true, over-cap results are summarized via the cheap `simple` model (SHA-256 cached) instead of hard-truncated; falls back to truncation on error. |

**Trade-off:** the agent reads each tool result on the *very next* call, so an
over-aggressive cap can starve it of output it needs. Start disabled, enable with a
generous cap, and verify the agent still functions before tightening.

## 4. Model tier & reasoning budget per role

Each provider maps the 13 roles (Simple, SimpleJSON, PrimaryAgent, Assistant, Generator,
Refiner, Adviser, Reflector, Searcher, Enricher, Coder, Installer, Pentester) to a model,
price, and optional reasoning budget in `pkg/providers/<name>/config.yml`. The shipped
defaults are left intact; override them per deployment (e.g. via the Settings UI or a
custom config path) after measuring.

- **Reasoning budgets** (`reasoning.max_tokens`) are billed as output tokens. Trimming
  them for roles that don't need deep chains of thought (`searcher`, `enricher`,
  `installer`, `reflector`) is direct savings.
- **Model tiers**: keep `reflector / searcher / enricher / simple` on the cheapest tier
  (already Haiku-class). Evaluate moving `assistant`, `refiner`, `installer` down a tier
  where output quality tolerates it.

## 5. Iteration ceiling

`MAX_GENERAL_AGENT_TOOL_CALLS` (default 100) and `MAX_LIMITED_AGENT_TOOL_CALLS`
(default 20) cap iterations per agent, bounding worst-case runaway spend per task.
Lowering the general cap (e.g. 40–60) reduces worst-case cost; the effective floor is
`maxAgentShutdownIterations * 2`, and cutting too low can abort hard tasks early.

## Non-goals

- OpenAI caching is automatic — nothing to change.
- Gemini context caching is unsupported by the provider fork.
- The summarization algorithm itself (`pkg/csum`) and RAG/embedding sizing (bounded to
  top-3) are unchanged — only their thresholds are tunable.
