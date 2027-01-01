# インストールと起動

[GitHub Releases](https://github.com/yh2237/UtauTTS/releases) から環境と用途に合うZIPをダウンロードしてください。

| パッケージ | 用途 |
| :--- | :--- |
| `UtauTTS-win-x64.zip` | Windows x64向けGUI・CLI・HTTP Server |
| `UtauTTS-linux-x64.zip` | Linux x64向けGUI・CLI・HTTP Server |
| `UtauTTS-mac-arm64.zip` | Apple Silicon Mac向けGUI・CLI・HTTP Server |
| `UtauTTS-Server-win-x64.zip` | Windows x64向けHTTP Server単体版 |
| `UtauTTS-Server-linux-x64.zip` | Linux x64向けHTTP Server単体版 |
| `UtauTTS-Server-mac-arm64.zip` | Apple Silicon Mac向けHTTP Server単体版 |

---

## Windows

1. `UtauTTS-win-x64.zip` を任意のフォルダへ展開します。
2. 展開先の `utautts.exe` を実行します。

> **注意**: ZIP内のフォルダ構成（`runtime/` や `models/` など）は変えないでください。変えると合成エンジンやモデルを読み込めなくなります。

---

## macOS（Apple Silicon）

1. `UtauTTS-mac-arm64.zip` を展開します。
2. ターミナルで展開先に移動し、隔離属性（quarantine）を外して起動します。
   ```bash
   cd "/path/to/extracted-folder"
   xattr -rc "utautts.app" tools runtime
   open "utautts.app"
   ```

---

## Linux（x64）

Linux版はGUI版・Server単体版ともglibc 2.38以降が必要です。

ZIPを展開したら、実行ファイルに実行権限を付けて起動します。
```bash
chmod +x utautts tools/*
./utautts
```

ライブラリが足りないことがあります。次のコマンドで導入してください。
```bash
sudo apt-get update
sudo apt-get install -y libopengl0 libxcb-cursor0 libxcb-icccm4 libxcb-keysyms1 libxkbcommon-x11-0
```

---

## 更新

デスクトップ版（Windows・macOS・Linux）の更新にはアプリ内のアップデーターを使ってください。ZIPを手動で上書きしないでください。更新しても `voice/` と `config.ini` は残ります。

---

## 音源の追加と同梱音源

GUI版には「足立レイ ver3.5.0」を同梱しています。追加の音源を配置する手順と利用条件は [ボイスバンク](voicebank.md) を参照してください。

---

## HTTP Serverの起動

GUI版でもServer単体版でも、展開先フォルダで次のコマンドを実行します。GUIとは別に起動できます。

### Windows
```powershell
.\utautts-server.exe --voice-dir ".\voice"
```

### Linux
```bash
chmod +x utautts-server
./utautts-server --voice-dir ./voice
```

### macOS
```bash
xattr -rc "utautts-server" runtime
./utautts-server --voice-dir ./voice
```

起動後のAPIの使い方は [UtauTTS Server](server.md) を参照してください。
