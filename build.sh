#!/usr/bin/env bash
set -euo pipefail

root_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

go_command="go"
if [ "$(uname -s)" = "Linux" ]; then
  # shellcheck source=tools/linux-environment.sh
  source "${root_dir}/tools/linux-environment.sh"
  utautts_load_linux_env "${root_dir}"
  go_command="$(utautts_resolve_go "${root_dir}" || echo go)"
fi

cd "${root_dir}"
exec "${go_command}" run ./cmd/tools/build "$@"
