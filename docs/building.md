# 開発環境とビルド

コマンドはリポジトリ直下で実行します。ビルド処理は `cmd/tools/build` に集約しており、Windows では `.\build.bat`、Linux・macOS では `./build.sh`（または直接 `go run ./cmd/tools/build`）から同じサブコマンドを呼び出せます。

## 必要要件

- Go: 1.27.0 以降
- Qt: Qt 6.5 以降（Qt Quick, Qt Quick Controls, Qt Multimedia, Qt Concurrent, Qt Widgets）
- CMake & Ninja
- Python: 3.12 以降（参照照合モデルの初回変換時のみ）

---

## OS別のビルドコマンド

| 対象 | 実行環境 | コマンド |
| :--- | :--- | :--- |
| Windows x64 | Windows (PowerShell / CMD) | `.\build.bat win` |
| Linux x64 | Linux (Debian / Ubuntu等) | `./build.sh linux` |
| Linux x64 | Windows (WSL2) | `.\build.bat linux` |
| macOS arm64 | Apple Silicon Mac | `./build.sh macos` |
| Web版 (WASM) | Windows / Linux / macOS | `.\build.bat web` / `./build.sh web` |

配布用のZIPは `release/` に出力されます。

参照照合に使うモデル（約1GB）はGitで管理していません。ビルドの前に次を実行して `models/reference/` へ取得してください。

```bash
go run ./cmd/tools/build models
```

---

## 開発用サーバーの起動

ソースから直接ローカルAPIサーバーを起動するときは次を実行します。
- Windows: `.\dev.bat`
- Linux / macOS: `./dev.sh`

WORLDとOpen JTalkのライブラリおよび辞書は `runtime/` から読み込みます。初回は次を実行して用意してください。

```bash
go run ./cmd/tools/build native
```

---

## Web版のビルド

emsdk を有効にした状態で次を実行すると、Go WASM・WORLD WASM・Open JTalk WASM・Qt WebAssembly UI を順にビルドし、`build/web-release` へまとめます。

```bash
go run ./cmd/tools/build web
```

個別に実行することもできます。

- `web-go`: Go WASM・JSブリッジ・ONNX Runtime Web・同梱モデルと音源を `web/dist` に出力
- `web-world`: WORLD WASM を `web/dist/world` に出力
- `web-openjtalk`: Open JTalk WASM と辞書を `web/dist/openjtalk` に出力
- `web-qt`: Qt WebAssembly UI をビルドし `build/web-release` を組み立て（必要に応じて `QT_WASM_DIR` と `QT_HOST_PATH` を指定）
- `web-serve`: `build/web-release` を COOP/COEP ヘッダー付きでローカル配信（既定 `http://127.0.0.1:8081/`）

参照照合のモデルは大きいため、`tools/web-reference/export.py` で作成したフォルダを `UTAUTTS_WEB_REFERENCE`（または `-reference`）に指定した場合のみコピーします。

---

## テストの実行

```bash
go run ./cmd/tools/build test
```
