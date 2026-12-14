#!/usr/bin/env bash

# 通常はPATHと.venvから解決し、.envはQT_ROOTなどの上書きに使う。

utautts_load_linux_env() {
  local root_dir="$1"
  if [ -f "${root_dir}/.env" ]; then
    set -a
    source <(sed 's/\r$//' "${root_dir}/.env")
    set +a
  fi
}

utautts_resolve_executable() {
  local requested="$1"
  if [[ "${requested}" == */* ]]; then
    [ -x "${requested}" ] || return 1
    printf '%s\n' "${requested}"
    return 0
  fi
  command -v "${requested}"
}

utautts_go_install_root() {
  local user_data_dir="${XDG_DATA_HOME:-${HOME}/.local/share}"
  printf '%s\n' "${UTAUTTS_GO_ROOT:-${user_data_dir}/utautts/go/1.27.0}"
}

utautts_resolve_go() {
  local root_dir="$1"
  local candidate=""

  if [ -n "${GO_BIN:-}" ]; then
    candidate="$(utautts_resolve_executable "${GO_BIN}" || true)"
  fi
  if [ -z "${candidate}" ]; then
    candidate="$(utautts_resolve_executable "$(utautts_go_install_root)/bin/go" || true)"
  fi
  if [ -z "${candidate}" ] && [ -n "${root_dir}" ]; then
    candidate="$(utautts_resolve_executable "${root_dir}/build/toolchain/go/1.27.0/bin/go" || true)"
  fi
  if [ -z "${candidate}" ]; then
    candidate="$(utautts_resolve_executable go || true)"
  fi
  if [ -z "${candidate}" ]; then
    candidate="$(utautts_resolve_executable /usr/local/go/bin/go || true)"
  fi
  [ -n "${candidate}" ] || return 1
  printf '%s\n' "${candidate}"
}

utautts_resolve_python() {
  local root_dir="$1"
  local candidate="${PYTHON:-}"
  if [ -z "${candidate}" ] && [ -x "${root_dir}/.venv/bin/python" ]; then
    candidate="${root_dir}/.venv/bin/python"
  elif [ -z "${candidate}" ]; then
    candidate="python3"
  fi

  candidate="$(utautts_resolve_executable "${candidate}" || true)"
  [ -n "${candidate}" ] || return 1
  printf '%s\n' "${candidate}"
}

utautts_qt_install_root() {
  local user_data_dir="${XDG_DATA_HOME:-${HOME}/.local/share}"
  printf '%s\n' "${user_data_dir}/utautts/qt"
}

utautts_linux_gui_runtime_packages=(
  libdbus-1-3 libegl1 libfontconfig1 libgl1 libglx0 libgssapi-krb5-2 libopengl0 libpulse0
  libwayland-client0 libwayland-cursor0 libwayland-egl1 libx11-xcb1
  libxcb1 libxcb-cursor0 libxcb-glx0 libxcb-icccm4 libxcb-image0 libxcb-keysyms1 libxcb-randr0
  libxcb-render0 libxcb-render-util0 libxcb-shape0 libxcb-shm0 libxcb-sync1 libxcb-xfixes0 libxcb-xkb1
  libxkbcommon0 libxkbcommon-x11-0
)
