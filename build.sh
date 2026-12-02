#!/usr/bin/env bash
set -euo pipefail

root_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
system_name="$(uname -s)"

default_target="linux"
case "${system_name}" in
  MINGW*|MSYS*|CYGWIN*) default_target="win" ;;
  Darwin*) default_target="macos" ;;
esac

target="${1:-${default_target}}"
if [ "$#" -gt 0 ]; then
  shift
fi

run_linux_build_through_wsl() {
  if ! command -v wsl.exe >/dev/null 2>&1; then
    echo 'WSL is required to build the Linux package from Windows.' >&2
    echo 'Install WSL2 with a Linux distribution, then run ./tools/setup-linux.sh inside WSL.' >&2
    exit 1
  fi

  local windows_root="${root_dir}"
  if command -v cygpath >/dev/null 2>&1; then
    windows_root="$(cygpath -w "${root_dir}")"
  elif command -v wslpath >/dev/null 2>&1; then
    windows_root="$(wslpath -w "${root_dir}")"
  fi

  local wsl_root
  wsl_root="$(MSYS_NO_PATHCONV=1 wsl.exe wslpath -a "${windows_root}" 2>/dev/null | tr -d '\r' || true)"
  if [ -z "${wsl_root}" ]; then
    echo 'WSL could not translate the project path.' >&2
    echo 'Ensure a default Linux distribution is installed and initialized.' >&2
    exit 1
  fi

  # MSYS/Git BashによるWSLパスの変換を抑止する。
  MSYS_NO_PATHCONV=1 wsl.exe --cd "${wsl_root}" -- \
    bash -lc 'exec ./build.sh linux "$@"' -- "$@"
}

if [[ "${target}" == "linux" ]]; then
  case "${system_name}" in
    MINGW*|MSYS*|CYGWIN*)
      run_linux_build_through_wsl "$@"
      exit 0
      ;;
  esac
fi

go_command="go"
if [[ "${system_name}" == "Linux" && -f "${root_dir}/tools/linux-environment.sh" ]]; then
  # shellcheck source=tools/linux-environment.sh
  source "${root_dir}/tools/linux-environment.sh"
  utautts_load_linux_env "${root_dir}"
  go_command="$(utautts_resolve_go "${root_dir}" || echo go)"
fi

cd "${root_dir}"
exec "${go_command}" run ./cmd/tools/build "${target}" "$@"
