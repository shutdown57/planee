export const helpCommands = {
  build: [
    'mkdir -p "$HOME/.local/bin"',
    '(cd api && go build -o "$HOME/.local/bin/planee-agent" ./cmd/planee-agent)',
  ].join('\n'),
  skill: [
    'mkdir -p "$HOME/.agents/skills" "$HOME/.claude/skills"',
    'cp -R skills/planee "$HOME/.agents/skills/"',
    'cp -R skills/planee "$HOME/.claude/skills/"',
  ].join('\n'),
  configure: [
    'read -rs PLANEE_SETUP_TOKEN',
    'printf \'%s\' "$PLANEE_SETUP_TOKEN" | "$HOME/.local/bin/planee-agent" configure \\',
    '  --profile codex --origin https://planee.example.com --token-stdin',
    'unset PLANEE_SETUP_TOKEN',
  ].join('\n'),
  codex: 'codex mcp add planee -- "$HOME/.local/bin/planee-agent" mcp --profile codex',
  claude: 'claude mcp add --scope user --transport stdio planee -- "$HOME/.local/bin/planee-agent" mcp --profile claude',
  link: [
    '"$HOME/.local/bin/planee-agent" link --profile codex \\',
    '  https://planee.example.com/w/WORKSPACE_ID/projects/PROJECT_ID',
  ].join('\n'),
  platform: [
    'docker compose exec -T api planee platform-admin grant --email "admin@example.com"',
    'docker compose exec -T api planee platform-admin revoke --email "admin@example.com"',
  ].join('\n'),
} as const
