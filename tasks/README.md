# tasks/

The canonical multi-step demo lives here.

- `multi_step_demo.yaml` : the 8-call scripted plan touching every tool.
- `agentlab.yaml` : top-level config pointing at the plan + every tool argv.
- `http_fixtures.json` : fixture map consumed by `http_get` in CI (no network).

Add your own plans by following the same YAML shape; point `--config` at a
new top-level YAML that references your task file.
