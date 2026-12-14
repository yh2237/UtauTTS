#!/usr/bin/env bash
set -euo pipefail

root_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=linux-environment.sh
source "${root_dir}/tools/linux-environment.sh"
utautts_load_linux_env "${root_dir}"
unset LD_LIBRARY_PATH QT_PLUGIN_PATH QT_QPA_PLATFORM_PLUGIN_PATH QML2_IMPORT_PATH QML_IMPORT_PATH

python_command="$(utautts_resolve_python "${root_dir}" || true)"
go_command="$(utautts_resolve_go "${root_dir}" || true)"
release_root="${1:-${root_dir}/release}"
gui_zip="${release_root}/UtauTTS-linux-x64.zip"
server_zip="${release_root}/UtauTTS-Server-linux-x64.zip"
temporary_root="$(mktemp -d -t utautts-linux-release-test-XXXXXX)"
server_pid=""

cleanup() {
  if [ -n "${server_pid}" ] && kill -0 "${server_pid}" 2>/dev/null; then
    kill "${server_pid}" 2>/dev/null || true
    wait "${server_pid}" 2>/dev/null || true
  fi
  rm -rf "${temporary_root}"
}
trap cleanup EXIT

fail() {
  echo "$*" >&2
  exit 1
}

has_linux_audio_service() {
  local runtime_directory="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
  if command -v pactl >/dev/null 2>&1; then
    if timeout 5 pactl info >/dev/null 2>&1; then
      return 0
    fi
  fi
  if command -v pw-cli >/dev/null 2>&1; then
    if timeout 5 pw-cli info 0 >/dev/null 2>&1; then
      return 0
    fi
  fi
  if ! command -v pactl >/dev/null 2>&1 && ! command -v pw-cli >/dev/null 2>&1 && \
     { [ -S "${runtime_directory}/pipewire-0" ] || [ -S "${runtime_directory}/pulse/native" ]; }; then
    return 0
  fi
  return 1
}

for command_name in curl fc-list timeout unzip readelf; do
  command -v "${command_name}" >/dev/null 2>&1 || fail "${command_name} is required"
done
[ -n "${python_command}" ] || fail 'python3 is required'
[ -n "${go_command}" ] || fail 'go is required'
japanese_fonts="$(fc-list :lang=ja 2>/dev/null)"
[ -n "${japanese_fonts}" ] || fail 'a Japanese font is required; install fonts-noto-cjk'
for archive in "${gui_zip}" "${server_zip}"; do
  [ -f "${archive}" ] || fail "release archive is missing: ${archive}"
  unzip -tq "${archive}" >/dev/null
done

gui_root="${temporary_root}/gui"
server_root="${temporary_root}/server"
mkdir -p "${gui_root}" "${server_root}"
gui_root="$(cd "${gui_root}" && pwd -P)"
unzip -q "${gui_zip}" -d "${gui_root}"
unzip -q "${server_zip}" -d "${server_root}"
(cd "${root_dir}" && "${go_command}" run ./cmd/tools/build check-relocations "${gui_root}/utautts")

for required in \
  "${gui_root}/utautts" \
  "${gui_root}/utautts-server" \
  "${gui_root}/libutautts_native.so" \
  "${gui_root}/tools/utautts-cli" \
  "${gui_root}/tools/utautts-ustx" \
  "${gui_root}/tools/utautts-updater" \
  "${gui_root}/runtime/utautts-openjtalk-engine.so" \
  "${gui_root}/runtime/utautts-world-engine.so" \
  "${server_root}/utautts-server" \
  "${server_root}/README.md" \
  "${gui_root}/LICENSE" \
  "${gui_root}/LICENSE-SCOPE.md" \
  "${gui_root}/THIRD_PARTY_NOTICES.txt" \
  "${gui_root}/THIRD_PARTY_NOTICES-LINUX-GUI.txt" \
  "${gui_root}/licenses/Qt/LGPL-3.0.txt" \
  "${gui_root}/licenses/Qt/GPL-3.0.txt" \
  "${gui_root}/licenses/Qt/Qt-SOURCE-OFFER.txt" \
  "${gui_root}/licenses/Qt/Qt-RELINK-INSTRUCTIONS.txt" \
  "${gui_root}/licenses/Qt/Qt-THIRD-PARTY-ATTRIBUTIONS.txt" \
  "${gui_root}/licenses/Qt/Qt-SBOM-MANIFEST.txt" \
  "${gui_root}/licenses/ICU/LICENSE.txt" \
  "${gui_root}/lib/libQt6Core.so.6" \
  "${gui_root}/lib/libQt6Quick.so.6" \
  "${gui_root}/lib/libQt6Multimedia.so.6" \
  "${gui_root}/plugins/platforms/libqxcb.so" \
  "${gui_root}/plugins/platforms/libqwayland-egl.so" \
  "${gui_root}/plugins/platforms/libqoffscreen.so" \
  "${gui_root}/qml/QtQuick/Controls/Fusion/qmldir" \
  "${gui_root}/docs/README.md" \
  "${gui_root}/docs/installation.md" \
  "${gui_root}/docs/building.md" \
  "${gui_root}/docs/technical-design.md" \
  "${gui_root}/licenses/WORLD/WORLD-LICENSE.txt" \
  "${gui_root}/licenses/WORLD/OOURA-NOTICE.txt" \
  "${gui_root}/licenses/WORLD/MACRODEFINITIONS-LICENSE.txt" \
  "${gui_root}/licenses/OpenJTalk/MECAB_COPYING.txt" \
  "${gui_root}/licenses/OpenJTalk/MECAB_NAIST_JDIC_COPYING.txt" \
  "${gui_root}/licenses/OpenJTalk/OPENJTALK_COPYING.txt" \
  "${gui_root}/runtime/open_jtalk_dic_utf_8-1.11/COPYING" \
  "${server_root}/licenses/OpenJTalk/MECAB_COPYING.txt" \
  "${server_root}/licenses/OpenJTalk/MECAB_NAIST_JDIC_COPYING.txt" \
  "${server_root}/licenses/OpenJTalk/OPENJTALK_COPYING.txt" \
  "${server_root}/runtime/open_jtalk_dic_utf_8-1.11/COPYING" \
  "${server_root}/models/README.md" \
  "${server_root}/runtime/utautts-openjtalk-engine.so" \
  "${server_root}/runtime/utautts-world-engine.so"; do
  [ -f "${required}" ] || fail "required package file is missing: ${required}"
done
grep -q 'Linux GUI addendum' "${gui_root}/THIRD_PARTY_NOTICES.txt" \
  || fail 'Linux GUI Qt notice is missing from the package notice'
compgen -G "${gui_root}/lib/libicuuc.so.*" >/dev/null || fail 'ICU libraries are missing from lib/'
[ ! -e "${server_root}/THIRD_PARTY_NOTICES-LINUX-GUI.txt" ] \
  || fail 'server package contains the Linux GUI third-party addendum'
[ ! -e "${server_root}/lib" ] || fail 'server package contains Qt libraries'
for removed_license in FFmpeg-OPTIONAL.txt LGPL-2.1.txt; do
  [ ! -e "${gui_root}/licenses/Qt/${removed_license}" ] \
    || fail "Linux GUI package contains ${removed_license}"
done
bundled_ffmpeg="$(find "${gui_root}" -type f \( -iname '*ffmpeg*' -o -iname 'libavcodec*' -o -iname 'libavformat*' \
  -o -iname 'libavutil*' -o -iname 'libswresample*' -o -iname 'libswscale*' \) -print)"
[ -z "${bundled_ffmpeg}" ] || fail "FFmpeg files must not be bundled: ${bundled_ffmpeg}"
[ ! -e "${gui_root}/plugins/multimedia" ] || fail 'Qt Multimedia backend plugins must not be bundled'
symlinks="$(find "${gui_root}" -type l -print)"
[ -z "${symlinks}" ] || fail "the updater cannot extract symbolic links: ${symlinks}"
gui_runpath="$(readelf -d "${gui_root}/utautts" | sed -n 's/.*(RUNPATH).*\[\(.*\)\]/\1/p')"
[ "${gui_runpath}" = '$ORIGIN:$ORIGIN/lib' ] || fail "unexpected GUI RUNPATH: ${gui_runpath}"
elf_files=("${gui_root}/utautts")
while IFS= read -r candidate; do
  elf_files+=("${candidate}")
done < <(find "${gui_root}/lib" "${gui_root}/plugins" "${gui_root}/qml" -type f -name '*.so*' -print | sort)
for elf_file in "${elf_files[@]}"; do
  absolute_runpath="$(readelf -d "${elf_file}" | awk '/\(R(UN)?PATH\)/ && /\[\/|:\//')"
  [ -z "${absolute_runpath}" ] || fail "RUNPATH points outside the package: ${elf_file}"
  ldd_output="$(ldd "${elf_file}")"
  if grep -q 'not found' <<<"${ldd_output}"; then
    echo "${ldd_output}" >&2
    fail "unresolved shared-library dependencies: ${elf_file}"
  fi
  while read -r library arrow resolved _; do
    case "${library}" in libQt6*|libicu*) ;; *) continue ;; esac
    [ "${arrow}" = '=>' ] || continue
    case "$(realpath -m "${resolved}")" in
      "${gui_root}/lib/"*) ;;
      *) echo "${ldd_output}" >&2; fail "Qt or ICU is resolved outside the package: ${elf_file}" ;;
    esac
  done <<<"${ldd_output}"
done
for package_root in "${gui_root}" "${server_root}"; do
  (cd "${root_dir}" && "${go_command}" run ./cmd/tools/build verify-go-licenses \
    --package-dir "${package_root}" \
    --root "${root_dir}" \
    --go "${go_command}") \
    || fail "packaged Go licenses are invalid: ${package_root}"
  [ ! -e "${package_root}/licenses/OpenJTalk/DICTIONARY_COPYING.txt" ] \
    || fail "duplicate Open JTalk dictionary license is present: ${package_root}"
  [ ! -e "${package_root}/runtime/licenses/OPENSSL-NOTICE.txt" ] \
    || fail "obsolete OpenSSL notice is present: ${package_root}"
  [ ! -e "${package_root}/runtime/licenses/OPENSSL-LICENSE.txt" ] \
    || fail "obsolete OpenSSL license is present: ${package_root}"
done
voice_archives=()
while IFS= read -r candidate; do
  [[ -n "${candidate}" ]] && voice_archives+=("${candidate}")
done < <(find "${root_dir}/voice" -maxdepth 1 -type f -name '*.zip' -print | sort)
[[ "${#voice_archives[@]}" -eq 1 ]] || fail "expected exactly one source voicebank archive, found ${#voice_archives[@]}"
voice_archive="${voice_archives[0]}"
expected_voicebank_sha256='B96D1B21145F22E573AFD9EC8AEAAD0EC9CBAEE581C2623C64ADDEB31DE46B3D'
actual_voicebank_sha256="$(sha256sum "${voice_archive}" | awk '{print toupper($1)}')"
[[ "${actual_voicebank_sha256}" == "${expected_voicebank_sha256}" ]] \
  || fail "source voicebank hash mismatch: expected ${expected_voicebank_sha256}, got ${actual_voicebank_sha256}"
for package_root in "${gui_root}" "${server_root}"; do
  (cd "${root_dir}" && "${go_command}" run ./cmd/tools/build model-licenses \
    --models "${package_root}/models" \
    --embedded-models "${root_dir}/internal/speechtiming" \
    --package-root "${package_root}" \
    --check-only) \
    || fail "packaged model license metadata is invalid: ${package_root}"
  cmp -s "${root_dir}/LICENSE-SCOPE.md" "${package_root}/LICENSE-SCOPE.md" \
    || fail "package contains a stale LICENSE-SCOPE.md: ${package_root}"
  cmp -s "${root_dir}/THIRD_PARTY_NOTICES.txt" "${package_root}/THIRD_PARTY_NOTICES.txt" \
    || fail "package contains stale THIRD_PARTY_NOTICES.txt: ${package_root}"
  cmp -s "${root_dir}/models/README.md" "${package_root}/models/README.md" \
    || fail "package contains a stale models/README.md: ${package_root}"
  if find "${package_root}" -type f \( -path '*/data/*' -o -path '*/out/*' -o -path '*/.tmp-*/*' \) -print -quit | grep -q .; then
    fail "package contains ignored training/build data: ${package_root}"
  fi
done
for package_root in "${gui_root}" "${server_root}"; do
  [ ! -e "${package_root}/THIRD_PARTY_NOTICES-WINDOWS-GUI.txt" ] \
    || fail "Linux package contains the Windows GUI third-party addendum: ${package_root}"
  [ ! -e "${package_root}/licenses/openjtalk" ] \
    || fail "Open JTalk licenses are duplicated under a lowercase directory: ${package_root}"
  [ ! -e "${package_root}/Dependencies" ] \
    || fail "removed Dependencies directory is still packaged: ${package_root}"
done
for removed_runtime in libcoreclr.so libhostpolicy.so utautts-worldline-bridge.runtimeconfig.json utautts-worldline-bridge utautts-openjtalk-features; do
  [ ! -e "${server_root}/runtime/${removed_runtime}" ] && [ ! -e "${gui_root}/runtime/${removed_runtime}" ] \
    || fail "server package still contains an obsolete WORLD bridge file: ${removed_runtime}"
done
for executable in \
  "${gui_root}/utautts" \
  "${gui_root}/utautts-server" \
  "${gui_root}/tools/utautts-cli" \
  "${gui_root}/tools/utautts-ustx" \
  "${gui_root}/tools/utautts-updater" \
  "${server_root}/utautts-server"; do
  [ -x "${executable}" ] || fail "executable permission is missing: ${executable}"
done
for packaged_tool in "${gui_root}/tools/"*; do
  case "$(basename "${packaged_tool}")" in
    utautts-cli|utautts-ustx|utautts-updater) ;;
    *) fail "GUI release package contains an unexpected tool: ${packaged_tool}" ;;
  esac
done
voicebank="$(find "${gui_root}/voice" -mindepth 1 -maxdepth 1 -type d -print -quit)"
[ -n "${voicebank}" ] || fail 'GUI package contains no bundled voicebank'
work_dir="${temporary_root}/work"
mkdir -p "${work_dir}"

if [ "${UTAUTTS_SKIP_GUI_SELF_TEST:-0}" = "1" ]; then
  echo 'Skipping packaged Linux GUI self-test (UTAUTTS_SKIP_GUI_SELF_TEST=1)'
elif has_linux_audio_service || [ "${UTAUTTS_REQUIRE_GUI_SELF_TEST:-0}" = "1" ]; then
  (
    cd "${gui_root}"
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
      timeout 120 ./utautts --self-test >"${work_dir}/gui.stdout.log" 2>"${work_dir}/gui.stderr.log"
  ) || {
    tail -100 "${work_dir}/gui.stderr.log" >&2 || true
    fail 'packaged Linux GUI self-test failed'
  }
else
  echo 'Skipping packaged Linux GUI self-test: no PipeWire/PulseAudio session was detected'
fi

(
  cd "${gui_root}"
  LD_DEBUG=libs LD_DEBUG_OUTPUT="${work_dir}/gui-ld" QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    timeout 60 ./utautts --startup-check >"${work_dir}/gui-startup.log" 2>&1
) || {
  cat "${work_dir}/gui-startup.log" >&2 || true
  fail 'packaged Linux GUI failed the startup check'
}
loaded_libraries="$(cat "${work_dir}"/gui-ld.* | awk '/calling init: / { print $NF }' | sort -u)"
grep -qxF "${gui_root}/plugins/platforms/libqoffscreen.so" <<<"${loaded_libraries}" \
  || fail 'the GUI did not load the bundled Qt platform plugin'
loaded_outside="$(awk -v root="${gui_root}/" '/(libQt6|libicu|\/plugins\/|\/qml\/)/ && index($0, root) != 1' <<<"${loaded_libraries}")"
[ -z "${loaded_outside}" ] || fail "Qt was loaded from outside the package: ${loaded_outside}"

smoke_text='こんにちは'
"${gui_root}/tools/utautts-cli" --voicebank "${voicebank}" --text "${smoke_text}" \
  --method waveform-synthesis --prosody frame-intonation-tcn-v12 \
  --apply-pitch --intonation-strength 1 --out "${work_dir}/utautts-world.wav"
[ "$(stat -c %s "${work_dir}/utautts-world.wav")" -gt 44 ] || fail 'synthesis output is empty'
if "${gui_root}/tools/utautts-cli" --method waveform-synthesis --voicebank "${voicebank}" \
    --text "${smoke_text}" --mora-ms NaN --out "${work_dir}/nan.wav" \
    >"${work_dir}/nan.stdout.log" 2>"${work_dir}/nan.stderr.log"; then
  fail 'packaged CLI accepted NaN input'
fi
if grep -qi panic "${work_dir}/nan.stderr.log"; then
  fail 'packaged CLI panicked on NaN input'
fi

port="$("${python_command}" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
(
  cd "${work_dir}"
  exec "${gui_root}/utautts-server" --host 127.0.0.1 --port "${port}"
) >"${work_dir}/server.stdout.log" 2>"${work_dir}/server.stderr.log" &
server_pid=$!
base_url="http://127.0.0.1:${port}"
for _ in $(seq 1 100); do
  if curl -fsS "${base_url}/api/health" >"${work_dir}/health.json" 2>/dev/null; then
    break
  fi
  kill -0 "${server_pid}" 2>/dev/null || {
    cat "${work_dir}/server.stderr.log" >&2
    fail 'packaged Linux server exited during startup'
  }
  sleep 0.1
done
curl -fsS "${base_url}/api/health" >/dev/null || fail 'packaged Linux server health check timed out'
curl -fsS "${base_url}/" | grep -q 'UtauTTS Server Console' || fail 'server console is unavailable'
curl -fsS "${base_url}/api/voicebanks" >"${work_dir}/voicebanks.json"
curl -fsS "${base_url}/api/models" >"${work_dir}/models.json"
curl -fsS "${base_url}/api/settings" >"${work_dir}/settings.json"

test ! -e "${gui_root}/renderer" || fail 'removed renderer directory is still packaged'
VOICEBANK_JSON="${work_dir}/voicebanks.json" REQUEST_DIR="${work_dir}" "${python_command}" - <<'PY'
import json
import os
from pathlib import Path

root = Path(os.environ["REQUEST_DIR"])
with open(os.environ["VOICEBANK_JSON"], encoding="utf-8") as stream:
    voices = json.load(stream).get("voicebanks", [])
if not voices:
    raise SystemExit("server returned no voicebank")
voice = voices[0]["id"]
(root / "analyze.json").write_text(json.dumps({"text": "こんにちは", "language": "ja"}, ensure_ascii=False), encoding="utf-8")
(root / "synthesize.json").write_text(json.dumps({
    "text": "こんにちは", "voicebank_id": voice, "language": "ja", "method": "waveform-synthesis", "mora_duration_ms": 120
}, ensure_ascii=False), encoding="utf-8")
(root / "world-pitch.json").write_text(json.dumps({
    "text": "こんにちは", "voicebank_id": voice, "language": "ja", "method": "waveform-synthesis",
    "model_id": "frame-intonation-tcn-v12",
    "intonation_strength": 1, "apply_pitch": True,
}, ensure_ascii=False), encoding="utf-8")
(root / "batch.json").write_text(json.dumps({"items": [
    {"name": "first.wav", "request": {"text": "こんにちは", "voicebank_id": voice, "language": "ja", "method": "waveform-synthesis"}},
    {"name": "second.wav", "request": {"kana": "あ", "voicebank_id": voice, "language": "ja", "method": "waveform-synthesis"}}
]}, ensure_ascii=False), encoding="utf-8")
PY

curl -fsS -H 'Content-Type: application/json; charset=utf-8' --data-binary @"${work_dir}/analyze.json" \
  "${base_url}/api/analyze" >"${work_dir}/analysis.json"
ANALYSIS_JSON="${work_dir}/analysis.json" MODELS_JSON="${work_dir}/models.json" \
SETTINGS_JSON="${work_dir}/settings.json" "${python_command}" - <<'PY'
import json
import os

def load(name):
    with open(os.environ[name], encoding="utf-8") as stream:
        return json.load(stream)

analysis = load("ANALYSIS_JSON")
if not analysis.get("reading") or not analysis.get("morae"):
    raise SystemExit("server analysis returned no reading")
if not load("MODELS_JSON").get("models"):
    raise SystemExit("server returned no model")
if not load("SETTINGS_JSON").get("settings"):
    raise SystemExit("server returned no setting")
PY
curl -fsS -H 'Content-Type: application/json; charset=utf-8' --data-binary @"${work_dir}/synthesize.json" \
  "${base_url}/api/synthesize/audio" >"${work_dir}/server.wav"
[ "$(stat -c %s "${work_dir}/server.wav")" -gt 44 ] || fail 'server synthesis output is empty'
curl -fsS -H 'Content-Type: application/json; charset=utf-8' --data-binary @"${work_dir}/world-pitch.json" \
  "${base_url}/api/synthesize/audio" >"${work_dir}/server-world-pitch.wav"
[ "$(stat -c %s "${work_dir}/server-world-pitch.wav")" -gt 44 ] || fail 'server WORLD pitch synthesis output is empty'
curl -fsS -H 'Content-Type: application/json; charset=utf-8' --data-binary @"${work_dir}/batch.json" \
  "${base_url}/api/synthesize/batch" >"${work_dir}/batch.zip"
unzip -tq "${work_dir}/batch.zip" >/dev/null
curl -fsS -X POST -H 'Content-Type: application/json' --data '{}' \
  "${base_url}/api/voicebanks/reload" >"${work_dir}/reload.json"

kill "${server_pid}"
wait "${server_pid}" || true
server_pid=""
echo 'Linux release package smoke test passed'
