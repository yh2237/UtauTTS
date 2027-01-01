# UtauTTS 技術設計ガイド

## 1. 合成方式の概要

UtauTTSはUTAUボイスバンクの原音の声質を保って文章を読み上げる音声合成システムです。`oto.ini` に基づく原音の選択・配置・時間伸縮と機械学習モデルによる韻律を組み合わせる連結型の波形合成で読み上げます。

---

## 2. システム全体像

GUI、CLI、HTTP Serverはどれも共通の `synth.Service` を通して処理します。

```text
[ GUI (Qt/QML) ]   [ CLI ]   [ HTTP Server ]
          │           │             │
          └─────┬─────┴─────────────┘
                ▼
          synth.Service
          ├── Language Frontends （読み・音素・モーラ分解）
          ├── g2p （数字・通貨・外来語・混在文字の前処理）
          ├── Open JTalk          （日本語の読み、アクセント句・単語・品詞特徴の抽出）
          ├── Voicebank Resolver  （原音候補ラティスとViterbi経路探索）
          ├── Prosody Model       （10msピッチ曲線の予測）
          └── Plan Builder        （中間表現 Plan の構築）
                │
                ▼
          render
          └── WORLD phrase        （utautts-world-phrase）
                │
                ▼
          音声波形 (PCM) + 診断レポート (RenderReport)
```

### 処理パイプライン

1. 言語解析（Frontend）: テキストを読み・音素・モーラの列に変換します。日本語ではOpen JTalkのライブラリ（WebAssembly版はWasmモジュール）で読みと言語特徴量を求めます。
2. 発話設計（Prosody）: 抑揚モデル（TCN）で10msごとの相対ピッチ（cent）を予測します。
3. 原音選択（Lattice & Viterbi）: ボイスバンクから原音候補を集め、Target CostとConcatenation Costから最適な経路を決めます。同じWAV内で連続する原音には加点します。
4. 計画生成（Plan Builder）: `oto.ini` の設定値と目標の長さを突き合わせて各原音の配置時刻を決めます。
5. 波形描画（Render）: `utautts-world-phrase` で原音ごとのWORLD音響特徴量（F0・スペクトル包絡・非周期性指標）を時間軸に並べて補間し、まとめて再合成します。

英語・中国語・スペイン語・ポルトガル語・韓国語ではフレーズの描画の途中でスペクトル包絡をその言語の発音に近づけます（[発音補正](how-utautts-speaks.md#9-発音補正)）。目標の包絡は `internal/acousticmodel` が計画の音素から予測し、`internal/spectralenvelope` が差を求めて掛けます。使えるレンダラーは `utautts-world-phrase` だけです。

WORLDの解析はフレーム周期を10ms、D4Cのしきい値を0にします。F0は音源の `.frq` から読み、`.frq` がなければHarvestで求めます。

---

## 3. 日本語音声における補正パイプライン

原音の声質（スペクトル包絡）は変えず、自然な発話にするための補正を段階ごとに掛けます。

| 段階 | 補正内容 | 処理モジュール | 設定項目 |
| :--- | :--- | :--- | :--- |
| 原音選択 | 収録のない「ヴ」「デュ」などを同じ行の音で代替 | `voicebank` | なし |
| 発話設計 | 文末の音調（疑問文の語尾上げなど）を付加 | `tts/japanese_boundary.go` | `boundary_tone` |
| 発話設計 | 文脈（助詞・句末）に応じたモーラ長の補正 | `tts/japanese_duration.go` | `context_duration` |
| 発話計画 | 句読点の種類に応じた休止長の調整 | `plan/pause_context.go` | `pause_context` |
| 描画（WORLD） | 母音の伸ばしすぎの抑制（長音の音質を保つ） | `render/base/timing.go` | `stretch_adapt` |
| 描画（WORLD） | 子音の前後の小さなピッチの動き（Micro-prosody） | `tts/japanese_microprosody.go` | `microprosody` |
| 描画（WORLD） | 原音の強弱の変化に基づくモーラ内の時間配分の調整 | `speechtiming`, `worldrender` | `timing_warp` |

---

## 4. 中間表現「Plan」の役割

原音の選択と波形の描画を切り離すため、`internal/plan` の `Plan` 構造体を中間表現にします。主な内容は次のとおりです。
- モーラの位置、音素の文脈、使うWAV、`oto.ini` の適用値（offset, consonant, cutoff, preutterance, overlap）
- 目標のタイミング（開始時刻・モーラ長）
- ピッチ係数、音量係数、経路探索のスコア

Planは読み取り専用として扱い、描画時に補正した結果は `RenderReport` に分けて記録します。

---

## 5. キャッシュとリソース管理

応答を速くするため、各層でキャッシュを使います。
- ボイスバンクの定義: メモリに保持します。
- Open JTalkの辞書: ライブラリを同じプロセスに読み込み、辞書（約100MB）を読み込んだまま保持します。
- WAVと音響特徴量: WAV（`internal/sourceaudio`）とWORLDの音響特徴量（`internal/worldrender`）をそれぞれ最大256MiBのLRUキャッシュに保持し、再解析の手間を減らします。
- 発音補正の変換: 音源の声に合わせた変換をユーザーキャッシュ（`UtauTTS/voice-adaptation`）に保存し、録音のサイズ・更新時刻、`oto.ini`、UtauTTSのバージョンのどれかが変わると求め直します。
