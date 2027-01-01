# コマンドライン（CLI）

`tools/utautts-cli`（Windowsでは `tools/utautts-cli.exe`）で、ターミナルや外部プログラムから音声合成を実行します。

## 基本コマンド

### 基本の合成
```powershell
.\tools\utautts-cli.exe `
  --voicebank ".\voice\足立レイver3.5.0" `
  --text "あらゆる現実をすべて自分のほうへねじ曲げたのだ。" `
  --prosody frame-intonation-tcn-v12 `
  --out ".\out.wav"
```

日本語では `--prosody` を省略すると抑揚モデルを使いません。ほかの言語では省略すると同梱の抑揚モデルを使い、`--prosody none` を指定すると使いません。

- `--out -` を指定すると、合成終了後にWAV全体を標準出力へ書き出します。完了メッセージは標準エラー出力に出ます。
- テキストは `--text-file <path>`、読みは `--reading-file <path>` でファイルから読み込みます。どちらも `-` を指定すると標準入力から読み込みます。

`--out -` は `--json`、`--write-text`、`--write-lab` と併用できません。Windows PowerShell 5.1など、外部コマンドの出力を文字列に変換する環境ではWAVをリダイレクトせず、`--out out.wav` で直接保存してください。リダイレクトにはバイナリ出力を保つPowerShell 7.4以降などを使います。

---

## 入力

- `--text` は読み上げる文章、`--reading` は読み（かな、ARPAbet、Pinyinなど）を直接指定します。両方を指定すると `--reading` が優先され、`--text` は `--write-text` の出力にのみ使われます（標準エラー出力に警告が出ます）。
- 本文と読みは500文字までです。HTTP APIと同じ上限で、超えると引数エラーになります。
- `--request` は合成設定をJSONファイルで渡します（詳細は [JSONリクエストファイルからの合成](#jsonリクエストファイルからの合成)）。

---

## 主なオプション一覧

### 基本オプション
| オプション | 既定値 | 説明 |
| :--- | :--- | :--- |
| `--voicebank <dir>` | (必須) | 音源のディレクトリ |
| `--out <path>` | (必須) | 出力するWAVのパス（`-` で標準出力） |
| `--method <id>` | `waveform-synthesis` | 合成方式（`waveform-synthesis` のみ） |
| `--text <文字列>` | | 読み上げる文章 |
| `--reading <読み>` | | 読み（かな、ARPAbet、Pinyinなど）を直接指定 |
| `--text-file <path>` | | 入力テキストファイル（`-` で標準入力） |
| `--reading-file <path>` | | 入力する読みのファイル（`-` で標準入力。`--reading` と併用不可） |
| `--prosody <id>` | | 抑揚モデルID（例: `frame-intonation-tcn-v12`） |
| `--language <id>` | `ja` | 言語（`ja`, `en`, `zh`, `es`, `pt`, `ko`） |
| `--phonemizer <id>` | 自動 | 発音形式（`ja-kana`, `en-arpasing`, `zh-cvvc` など） |
| `--tone <音高>` | | 基準音程。省略するとCLASSICは `C4`、WORLDは原音の音高を使う。音程別の原音がある場合は指定に近い原音を選ぶ |
| `--color <声色>` | | 音源の声色（`character.yaml` のサブバンク） |
| `--dictionary <path>` | | ユーザー辞書（JSON） |
| `--timeout <時間>` | `0` | 合成の制限時間（例: `30s`。`0` で制限なし） |
| `--json` | `false` | 結果（読み、音声の長さ、合成単位の数など）やエラーをJSONで標準出力に出力 |

### パラメータ調整
| オプション | 既定値 | 説明 |
| :--- | :--- | :--- |
| `--mora-ms <ms>` | `120` | 基本モーラ長（ミリ秒、20〜1000） |
| `--pause-ms <ms>` | `180` | 句読点の休止時間（ミリ秒、0〜3000。0で休止なし） |
| `--leading-preutterance-ms <ms>` | `0` | 語頭の子音の先行長（ミリ秒、0〜300。0は `oto.ini` に従う） |
| `--mora-durations <path>` | | 手動モーラ長JSON。休止を含む全モーラ番号の配列で、先頭からの一部だけも指定できる |
| `--manual-pitch <path>` | | 手動ピッチJSON。`points[].position` は休止を含む全モーラ番号で、休止位置は指定不可 |
| `--intonation-strength` | `4` | 自動抑揚の強さ（0〜8） |
| `--apply-pitch` | `true` | ピッチ補正・抑揚曲線を波形に適用するか |
| `--boundary-tone` | `true` | 文末音調（疑問文の語尾上げなど）の適用 |
| `--microprosody` | `true` | 子音前後の微小ピッチ変動の再現（日本語WORLD合成時） |
| `--timing-warp` | `true` | WORLD合成で、原音の強弱の変化に合わせてモーラ内の時間を伸縮（日本語のみ） |
| `--pronunciation-correction` | `true` | 声の響きを英語・中国語・スペイン語・ポルトガル語・韓国語の発音に近づける（レンダラーが `world` のとき） |
| `--alias-policy` | `auto` | 原音選択ポリシー（`auto`, `vcv-prefer`, `cvvc-prefer`, `cv-only`。旧 `cvvc-enhanced` も可） |

範囲のある値は設定画面と同じ基準で検証され、範囲外は引数エラーになります。

### レンダラーと外部ツール
| オプション | 既定値 | 説明 |
| :--- | :--- | :--- |
| `--renderer <id>` | `world` | `world` または `classic` |
| `--resampler <id>` | 最初に見つかったもの | CLASSICで使うリサンプラー（`resamplers/` のIDまたは実行ファイル） |
| `--wavtool <id>` | `convergence` | CLASSICで使うWavtool（`convergence`、`simple`、`wavtools/` のID） |
| `--flags <文字列>` | なし | UTAU互換のフラグ |
| `--release-ms <ms>` | `20` | 原音1つのリリース長（0〜1000。`0` でリリースなし） |
| `--cvvc-transition-gain <値>` | 音源による | CVVCの接続音の音量（0〜1。CVVC優先時は0.35、それ以外は1） |
| `--cvvc-pre-boundary-fade` | 無効 | CVVCの接続音を次の子音の前でフェードする |

リサンプラーとWavtoolはCLASSICでのみ使います。ツールの探索結果は `--list resamplers` と `--list wavtools` で確認できます。

### 追加出力
| オプション | 説明 |
| :--- | :--- |
| `--plan-out <path>` | 原音の選択と配置時刻を記録した合成計画JSONを出力 |
| `--ustx-out <path>` | 合成パラメータをOpenUtauプロジェクト形式（`.ustx`）で書き出し |
| `--write-text` | WAVと同名のテキストファイル（`.txt`）を出力 |
| `--text-encoding <id>` | テキストファイルの文字コード（`utf-8` または `shift_jis`） |
| `--write-lab` | WAVと同名の音素ラベルファイル（`.lab`）を出力 |

---

## 診断・一覧表示コマンド

```bash
# 音源・モデルの一覧
utautts-cli --list voicebanks
utautts-cli --list models --json

# 音源・モデル・依存ファイルの確認（合成はしない）
utautts-cli --doctor --voicebank "voice/足立レイver3.5.0" --prosody frame-intonation-tcn-v12
```

`--list` には `voicebanks`、`models`、`renderers`、`resamplers`、`wavtools` を指定します。`--doctor` は確認した項目を1行ずつ出力し、最後に件数をまとめます。

---

## JSONリクエストファイルからの合成

HTTP APIと同じ構造のリクエストJSONを `--request` で渡して合成します。`--text` などの発話設定とは併用できず、設定はJSON側のフィールドで指定します（`--prosody` なら `model_id`）。音源は `voicebank_id` ではなく `--voicebank` で指定します。`release_ms` の省略時は20 msで、`0` を明示するときは `release_set` を `true` にします。

```bash
utautts-cli --voicebank "voice/足立レイver3.5.0" --request request.json --out out.wav
```

---

## 終了コード

| コード | 意味 | 主なエラーコード |
| :--- | :--- | :--- |
| `0` | 成功 | |
| `1` | 内部エラー（分類できない失敗、終了処理の失敗） | `shutdown_error` |
| `2` | 引数エラー（不明なフラグ、必須引数の不足、範囲外の値、併用できないフラグ） | `flag_parse_error`, `invalid_arguments` |
| `3` | 入力エラー（入力ファイルが読めない、UTF-8でない、JSONが不正） | `input_error` |
| `4` | リソース不足・初期化エラー（音源・抑揚モデル・Open JTalkが見つからない、初期化失敗） | `unavailable`, `initialization_error` |
| `5` | 合成エラー（合成失敗・タイムアウト・中断） | `synthesis_error`, `deadline_exceeded`, `canceled` |
| `6` | 出力エラー（WAV・計画JSON・USTX・サイドカーの書き込み失敗） | `output_error` |

---

## `--json` の出力

`--json` を指定すると、結果とエラーの両方をJSONで標準出力へ出力します（標準エラー出力には出しません）。

### 成功時

```json
{
  "ok": true,
  "result": {
    "path": "out.wav",
    "reading": "あらゆるげんじつを",
    "method": "waveform-synthesis",
    "duration_ms": 1240,
    "sample_rate": 44100,
    "channels": 1,
    "unit_count": 12,
    "phoneme_labels": "0 400000 a\n...",
    "diagnostics": []
  }
}
```

| フィールド | 型 | 説明 |
| :--- | :--- | :--- |
| `ok` | bool | 成功したか |
| `result.path` | string | 出力したWAVのパス |
| `result.reading` | string | 合成に使った読み |
| `result.method` | string | 合成方式 |
| `result.duration_ms` | number | 音声の長さ（ミリ秒） |
| `result.sample_rate` | number | サンプリング周波数 |
| `result.channels` | number | チャンネル数 |
| `result.unit_count` | number | 合成単位の数 |
| `result.phoneme_labels` | string | 音素ラベル（HTK形式） |
| `result.diagnostics` | array | 無効な設定などの診断 |
| `result.logs` | array | 途中経過（発音補正の準備など。ない場合は省略） |

`--version` は `version`、`--list` は `catalog`、`--doctor` は `doctor` を `result` の代わりに返します。

```json
{"ok": true, "version": {"name": "UtauTTS", "version": "v1.10.0"}}
{"ok": true, "catalog": {"kind": "models", "default_id": "none", "items": [], "problems": []}}
{"ok": true, "doctor": {"version": "v1.10.0", "os": "windows", "arch": "amd64", "checks": []}}
```

### 失敗時

```json
{
  "ok": false,
  "error": {
    "code": "invalid_arguments",
    "message": "--voicebank is required",
    "hint": "--voicebank <string>  path to a UTAU voicebank directory"
  }
}
```

| フィールド | 型 | 説明 |
| :--- | :--- | :--- |
| `ok` | bool | 常に `false` |
| `error.code` | string | エラーコード（終了コード表を参照） |
| `error.message` | string | エラー内容 |
| `error.hint` | string | 対処のヒント（ない場合は省略） |

`--doctor` は失敗時も `doctor` を返し、確認済みの項目が含まれます。
