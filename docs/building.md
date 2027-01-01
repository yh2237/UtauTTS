# 開発環境とビルド

コマンドはリポジトリ直下で実行します。ビルド処理は `cmd/tools/build` に集約しており、Windows では `.\build.bat`、Linux・macOS では `./build.sh`（または直接 `go run ./cmd/tools/build`）から同じサブコマンドを呼び出せます。

## 必要要件

- Go: 1.27.0 以降
- Qt: Qt 6.5 以降（Qt Quick, Qt Quick Controls, Qt Multimedia, Qt Concurrent, Qt Widgets）
- CMake & Ninja

---

## OS別のビルドコマンド

| 対象 | 実行環境 | コマンド |
| :--- | :--- | :--- |
| Windows x64 | Windows (PowerShell / CMD) | `.\build.bat win` |
| Linux x64 | Linux (Debian / Ubuntu等) | `./build.sh linux` |
| Linux x64 | Windows (WSL2) | `.\build.bat linux` |
| macOS arm64 | Apple Silicon Mac | `./build.sh macos` |
| Web版 (WASM) | Windows / Linux / macOS | [Web版のビルド](#web版のビルド) を参照 |

配布用のZIPは `release/` に出力されます。

Linuxでは先に `tools/setup-linux.sh` を実行し、ビルドに使うパッケージ、Go、Qtを導入します。Linux版のGUIはQtを同梱するので、ディストリビューションのQtではなくaqtinstallで取得するQt 6.8.3（gcc_64）を使います。ほかのキットを使うときは `QT_ROOT` にそのフォルダを指定してください。

---

## 開発用サーバーの起動

ソースから直接ローカルAPIサーバーを起動するときは、Windowsでは `.\build.bat dev`、Linux・macOSでは `./build.sh dev` を実行します。`sample/` の音源を読み込み、ほかのフォルダは `UTAUTTS_VOICE_DIR` で指定します。

WORLDとOpen JTalkのライブラリおよび辞書は `runtime/` から読み込みます。初回は次を実行して用意してください。

```bash
go run ./cmd/tools/build native
```

---

## Web版のビルド

配布版のソースはWeb版の「ライセンス」画面から入手できます。ビルドには [Qt 6.8.3](https://download.qt.io/archive/qt/6.8/6.8.3/submodules/) の `wasm_singlethread` キットと同じバージョンのデスクトップ用Qt、およびEmscripten（WORLD・Open JTalk用に6.0.10、Qt用に3.1.56）を使います。各キットの準備とコマンドは [Web版のビルド設定](https://github.com/yh2237/UtauTTS/blob/main/.github/workflows/wasm.yml) を参照してください。

Emscripten 6.0.10のemsdkを有効にして、Go WASM・WORLD WASM・Open JTalk WASMと同梱音源のデータを作ります。

```bash
go run ./cmd/tools/build web -skip-qt
```

続けて3.1.56のemsdkに切り替え、Qt WebAssembly UIをビルドして `build/web-release` へまとめます。

```bash
go run ./cmd/tools/build web-qt
```

個別に実行することもできます。

- `web-go`: Go WASM・JSブリッジ・同梱モデルと音源を `web/dist` に出力
- `web-world`: WORLD WASM を `web/dist/world` に出力
- `web-openjtalk`: Open JTalk WASM と辞書を `web/dist/openjtalk` に出力
- `web-voice`: Node.jsで同梱音源の発音補正データを作成（`web-go`、`web-world`、`web-openjtalk` のあとに実行）
- `web-qt`: Qt WebAssembly UI をビルドし `build/web-release` を組み立て（必要に応じて `QT_WASM_DIR` と `QT_HOST_PATH` を指定）
- `web-serve`: `build/web-release` を COOP/COEP ヘッダー付きでローカル配信（既定 `http://127.0.0.1:8081/`）

---

## テストの実行

Goのテストをまとめて実行します。

```bash
go run ./cmd/tools/build test
```

Qt/QMLのテストはデスクトップ版のQtでビルドして実行します。

```bash
cmake -S qt -B build/qt -G Ninja -DCMAKE_BUILD_TYPE=Release \
  -DCMAKE_PREFIX_PATH="<Qt 6のインストール先>" -DUTAUTTS_BUILD_QML_TESTS=ON
cmake --build build/qt --target utautts_qmltests
build/qt/utautts_qmltests -platform offscreen
```
