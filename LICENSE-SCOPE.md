# ライセンスの適用範囲

配布パッケージに含まれる各コンポーネントと適用ライセンスの対応です。各ライセンスの本文は [`licenses/`](./licenses/) と [第三者通知](./THIRD_PARTY_NOTICES.txt) に収録しています。

## 本体コード

UtauTTS本体のソースコードには [`LICENSE`](./LICENSE)（MIT License）が適用されます。

## 同梱モデルと辞書

| 対象 | 適用ライセンス / 通知ファイル |
| :--- | :--- |
| `frame-intonation-tcn-v12`（v10を内包） | MIT License (`licenses/TSUKUYOMI-CORPUS.txt`, `licenses/MINNADE-JSUT-CORPUS.txt`, `licenses/MFA-Japanese-NOTICE.txt`, `licenses/IRODORI-TEACHER-NOTICE.txt`) |
| `models/english-prosody-v6.safetensors` | MIT License (`licenses/ENGLISH-PROSODY-NOTICE.txt`) |
| `models/english-acoustic-v1.safetensors` | MIT License (`licenses/ENGLISH-ACOUSTIC-MODEL-NOTICE.txt`) |
| `models/chinese-prosody-v1.safetensors`、`models/chinese-acoustic-v1.safetensors` | MIT License (`licenses/CHINESE-PROSODY-NOTICE.txt`) |
| `models/spanish-prosody-v1.safetensors`、`models/spanish-acoustic-v1.safetensors` | MIT License (`licenses/SPANISH-PROSODY-NOTICE.txt`) |
| `models/portuguese-prosody-v1.safetensors`、`models/portuguese-acoustic-v1.safetensors` | MIT License (`licenses/PORTUGUESE-PROSODY-NOTICE.txt`) |
| `models/korean-prosody-v1.safetensors`、`models/korean-acoustic-v1.safetensors` | MIT License (`licenses/KOREAN-PROSODY-NOTICE.txt`) |
| `internal/g2p/en/lexicon/us_gold.json.gz`（英語の辞書: misaki） | Apache License 2.0 (`licenses/MISAKI-LEXICON-NOTICE.txt`, `licenses/APACHE-2.0.txt`) |
| `internal/g2p/en/lexicon/cmudict.dict.gz`（英語の補助辞書: CMUdict） | CMUdict license (`licenses/Go/CMUDICT-LICENSE.txt`) |
| `internal/g2p/zh/lexicon/words.txt.gz`（中国語の辞書） | MIT License、Apache License 2.0、Unicode License v3 (`licenses/CHINESE-LEXICON-NOTICE.txt`, `licenses/APACHE-2.0.txt`, `licenses/UNICODE.txt`) |
| `internal/g2p/en/english-g2p.bin`（英語の辞書外語用GRUモデル: g2p-en） | Apache License 2.0 (`licenses/G2P-EN-NOTICE.txt`, `licenses/APACHE-2.0.txt`) |

各モデルのライセンスと通知ファイルはJSONまたはsafetensorsのメタデータにも記録しています。ポルトガル語の母音表（`internal/g2p/pt/mid_vowels.txt`）はCC BY 4.0の辞書と録音から作成し、韓国語の例外読みの表（`internal/g2p/ko/lexicon.txt`）は手作業で作成してCC BY 4.0の録音に合わせて直しました。出典と加工内容は [ポルトガル語の通知](./licenses/PORTUGUESE-PROSODY-NOTICE.txt) と [韓国語の通知](./licenses/KOREAN-PROSODY-NOTICE.txt) に記載しています。学習元コーパスの利用条件は各配布元の規約に従います。詳細は [同梱モデルのライセンス](./models/README.md) を参照してください。

## 同梱ボイスバンク

GUI版とWeb版の初期音源「足立レイ ver3.5.0」には独自の利用規約があります。詳細は [同梱音源](https://github.com/yh2237/UtauTTS/blob/main/docs/voicebank.md#同梱音源) を確認してください。

## 第三者コンポーネント

Qt、WORLD、Open JTalk、Go依存ライブラリ、外部FFmpegなどには各開発元のライセンスが適用されます。互換処理で参照した公開コードは [第三者コードの出典](https://github.com/yh2237/UtauTTS/blob/main/docs/third-party-provenance.md) を参照してください。

同梱フォントのLINE Seed JPと、Web版のNoto Sans KR・Noto Sans SCにはSIL Open Font License 1.1が、アイコンフォントのMaterial SymbolsにはApache License 2.0が適用されます。

デスクトップ版はQtをLGPLv3の下で動的にリンクします。互換性のある改変版のQtに差し替えられ、LGPLv3が参照するGPLv3の本文も同梱しています。

## Web版

Qt for WebAssemblyを組み込んだWebアプリケーション全体は [GNU GPLバージョン3](https://github.com/yh2237/UtauTTS/blob/main/licenses/Qt/GPL-3.0.txt)（GPL-3.0-only）で配布します。配信中のバージョンのソースコードとビルド手順はWeb版の「ライセンス」画面から入手でき、Qtのソースや各ライセンスの参照先は [Web版の通知](https://github.com/yh2237/UtauTTS/blob/main/THIRD_PARTY_NOTICES-WEB.txt) にまとめています。

UtauTTSの自作コード単体は引き続きMIT Licenseで利用できます。音源やモデルなどの独立したデータにはそれぞれの利用条件が適用され、通常の読み上げ音声や利用者が作ったプロジェクトにGPLv3が適用されることはありません。

## リリースパッケージの構成

- GUI版: モデル、ランタイム、ライセンス文書、初期ボイスバンク、OS固有の通知
- Server版: モデル、ランタイム、ライセンス文書
- Web版: ブラウザで動くWasm、モデル、初期音源

Web版では「ライセンス」画面で各文書を確認できます。デスクトップ版とServer版には [`LICENSE`](./LICENSE)、`LICENSE-SCOPE.md`、[`THIRD_PARTY_NOTICES.txt`](./THIRD_PARTY_NOTICES.txt)、[`licenses/`](./licenses/) を同梱しています。

利用条件に競合がある場合は、各権利者が公開している原文ライセンスと配布条件が優先されます。
