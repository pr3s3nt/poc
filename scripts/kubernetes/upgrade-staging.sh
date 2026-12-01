#!/usr/bin/env bash
set -euo pipefail
umask 077

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
install_dir="$HOME/.orchestrator-staging"
config="$install_dir/config.json"
kubeconfig="$HOME/.kube/config"

for file in "$config" "$install_dir/installation.json" "$kubeconfig"; do
  if [[ ! -r "$file" ]]; then
    echo "Cannot read $file" >&2
    exit 1
  fi
done

context=$(node - "$config" <<'JS'
const fs = require('node:fs');
const config = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
if (config.environment !== 'staging' || typeof config.context !== 'string' || !config.context.trim()) {
  throw new Error('Expected a staging installation with an explicit context');
}
process.stdout.write(config.context);
JS
)

npm ci --prefix "$script_dir" --no-audit --no-fund
backup_root="$HOME/.orchestrator-staging-backups"
mkdir -p "$backup_root"
backup_dir=$(mktemp -d "$backup_root/upgrade-$(date +%Y%m%d-%H%M%S)-XXXXXX")
printf 'Staging context: %s\nBackup: %s\n' "$context" "$backup_dir"
exec node "$script_dir/run.mjs" upgrade --config "$config" --private "$install_dir" \
  --kubeconfig "$kubeconfig" --context "$context" --backup-dir "$backup_dir"
