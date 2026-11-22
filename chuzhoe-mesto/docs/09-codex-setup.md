# Codex setup

## Local requirements
- Install current Codex CLI (`npm install -g @openai/codex` if npm supported in your environment), and authenticate by running `codex login` or follow interactive CLI instructions.
- From project root run `codex`; give it the contents of `prompts/01-bootstrap.md`.
- Project `.codex/config.toml` applies only when project is trusted by Codex. Custom subagents in `.codex/agents/` are project-scoped.
- Personal tokens, MCP server credentials and preference overrides belong in `~/.codex/config.toml` (not in repo). `.codex/config.local.toml` is ignored by git but Codex does not necessarily auto-load it; don't assume it is active. Use user-level config or supported CLI `-c` overrides.
- Do not use `--yolo` or blanket security approval for this personal-data app.

## First commands
```bash
cp .env.example .env
# Edit .env passwords
docker compose up -d
docker compose ps
codex
```

## Prompt sequence
1. `prompts/01-bootstrap.md`: read docs and build skeleton.
2. `prompts/02-implement.md`: functional MVP, agent delegation.
3. `prompts/03-review.md`: security + QA + demo.

## Config notes
Current Codex subagents generally enabled by default, but `[agents] enabled = true` and role TOMLs are explicit. Keep models unspecified so user/account picks compatible model. Some personal keys are ignored in project-scoped configuration. Verify version via `codex --version`.

## Private local customization example
Store personal model setting in `~/.codex/config.toml`, for example:
```toml
# personal file, never committed
# model = "<model available in your account>"
```
Do not commit `.env`, tokens, recorded footage, case exports, or Codex session logs.
