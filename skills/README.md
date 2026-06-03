# actual-tui Skills

This directory contains [Claude Code skills](https://docs.anthropic.com/en/docs/claude-code/skills)
for the `actual-tui` project. Each skill teaches Claude how to use a specific
part of the stack.

## Available Skills

| Skill | Path | Description |
|---|---|---|
| `actual-budget` | `actual-budget/SKILL.md` | Drive `@actual-app/cli` to read and write Actual Budget data |

---

## Installing a Skill in Claude Code

### Option A — Copy into your user skills directory

```bash
cp -r skills/actual-budget ~/.claude/skills/actual-budget
```

After copying, the skill is available in any Claude Code session. Reload
Claude Code for it to take effect.

### Option B — Symlink (keeps it in sync with the repo)

```bash
ln -s "$(pwd)/skills/actual-budget" ~/.claude/skills/actual-budget
```

Changes to the skill file are reflected immediately without re-copying.

### Option C — Project-local skill (this repo only)

Claude Code also loads skills from `.claude/skills/` within a project:

```bash
mkdir -p .claude/skills
cp -r skills/actual-budget .claude/skills/actual-budget
```

---

## Pairing with actual-tui

The `actual-budget` skill requires `actual-tui` for authentication:

```bash
# Install actual-tui (build from source)
go install ./cmd/actual-tui

# Log in (OpenID or password, auto-detected)
actual-tui login --server https://actualbudget.example.com

# Verify
actual-tui whoami --json
```

The skill also requires the official `@actual-app/cli`:

```bash
npm install -g @actual-app/cli
# Requires Node.js >= 22
```

See `actual-budget/SKILL.md` for the full setup guide, including the token
bridge workaround and the recommended `actual-tui exec` fix.

---

## Contributing a New Skill

1. Create a subdirectory under `skills/`: `skills/<skill-name>/`.
2. Add a `SKILL.md` with YAML frontmatter (`name`, `description`) and
   step-by-step instructions for Claude.
3. Update this README's table.

Skill format reference: see `actual-budget/SKILL.md` for a working example.
