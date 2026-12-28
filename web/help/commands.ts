export const helpCommands = {
  install: 'install -Dm755 "$HOME/Downloads/planee-agent-linux-amd64" "$HOME/.local/bin/planee-agent"',
  skill: [
    'install -Dm644 "$HOME/Downloads/SKILL.md" "$HOME/.agents/skills/planee/SKILL.md"',
    'install -Dm644 "$HOME/Downloads/SKILL.md" "$HOME/.claude/skills/planee/SKILL.md"',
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
  // Help labels commands whose key starts with "windows" as PowerShell.
  windowsInstall: [
    'Unblock-File "$HOME\\Downloads\\planee-agent-windows-amd64.exe"',
    'New-Item -ItemType Directory -Force "$HOME\\.local\\bin" | Out-Null',
    'Copy-Item "$HOME\\Downloads\\planee-agent-windows-amd64.exe" "$HOME\\.local\\bin\\planee-agent.exe"',
  ].join('\n'),
  windowsSkill: [
    'New-Item -ItemType Directory -Force "$HOME\\.agents\\skills\\planee", "$HOME\\.claude\\skills\\planee" | Out-Null',
    'Copy-Item "$HOME\\Downloads\\SKILL.md" "$HOME\\.agents\\skills\\planee\\"',
    'Copy-Item "$HOME\\Downloads\\SKILL.md" "$HOME\\.claude\\skills\\planee\\"',
  ].join('\n'),
  windowsConfigure: [
    '$token = Read-Host -AsSecureString "Planee agent token"',
    '[Net.NetworkCredential]::new("", $token).Password | & "$HOME\\.local\\bin\\planee-agent.exe" configure --profile codex --origin https://planee.example.com --token-stdin',
    'Remove-Variable token',
  ].join('\n'),
  // PowerShell drops an unquoted -- when the client is installed as a .ps1 script.
  windowsCodex: 'codex mcp add planee "--" "$HOME\\.local\\bin\\planee-agent.exe" mcp --profile codex',
  windowsClaude: 'claude mcp add --scope user --transport stdio planee "--" "$HOME\\.local\\bin\\planee-agent.exe" mcp --profile claude',
  windowsLink: '& "$HOME\\.local\\bin\\planee-agent.exe" link --profile codex https://planee.example.com/w/WORKSPACE_ID/projects/PROJECT_ID',
  certificateCheck: 'sha256sum "$HOME/Downloads/planee-root-ca.crt"',
  windowsCertificateCheck: 'Get-FileHash "$HOME\\Downloads\\planee-root-ca.crt"',
  windowsCertificate: 'Import-Certificate -FilePath "$HOME\\Downloads\\planee-root-ca.crt" -CertStoreLocation Cert:\\LocalMachine\\Root',
  certificateArch: [
    'sudo cp "$HOME/Downloads/planee-root-ca.crt" /etc/ca-certificates/trust-source/anchors/',
    'sudo update-ca-trust',
  ].join('\n'),
  certificateDebian: [
    'sudo cp "$HOME/Downloads/planee-root-ca.crt" /usr/local/share/ca-certificates/',
    'sudo update-ca-certificates',
  ].join('\n'),
  certificateFedora: [
    'sudo cp "$HOME/Downloads/planee-root-ca.crt" /etc/pki/ca-trust/source/anchors/',
    'sudo update-ca-trust',
  ].join('\n'),
  certificateServer: [
    'ssh USER@SERVER sha256sum /opt/planee/planee-root-ca.crt',
    'scp USER@SERVER:/opt/planee/planee-root-ca.crt "$HOME/Downloads/"',
  ].join('\n'),
  platform: [
    'docker compose exec -T api planee platform-admin grant --email "admin@example.com"',
    'docker compose exec -T api planee platform-admin revoke --email "admin@example.com"',
  ].join('\n'),
} as const
