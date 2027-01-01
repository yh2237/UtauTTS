# 第三者コードの出典

UtauTTSが互換処理や移植のために参照した公開コードと、該当モジュールの一覧です。ライセンス本文は [`THIRD_PARTY_NOTICES.txt`](../THIRD_PARTY_NOTICES.txt) と [`licenses/`](../licenses/) にあります。

## OpenUtauとの互換処理

次のモジュールはOpenUtau（MIT License）の実装を参照しています。

- 音素のタイミング（`internal/render/base/openutau.go`）: 先行発声と重なりの長さ、つなぎ目の音量の変化の決め方
- フラグ（`internal/worldrender/flags.go`）: worldlineに合わせた声質（`g`）、声の張り（`Mt`）、有声の強さ（`Mv`）の処理
- リサンプラーの定義ファイル（`internal/render/classic/manifest.go`）: OpenUtauのYAML形式の読み込み
- プロジェクトの入出力（`internal/openutau/`、`cmd/tools/utautts-ustx/`）: OpenUtauのプロジェクトファイル（USTX）の書き出しと、音高の曲線をノートのピッチ点に直す方法（Bake Pitch）
- 英語の発音形式（`internal/phonemizer/english.go`）: Cadlaxa氏のEnglish C+V Phonemizerに基づくエイリアスの探索順と、English Arpasing Phonemizerに基づく母音の代替

## WORLD

`utautts-world-phrase` は、公式WORLD（Harvest、CheapTrick、D4C、Synthesis）のC++ソース（`third_party/world/`）からビルドしています。解析と合成を高速化するため `fft.cpp`、`harvest.cpp`、`cheaptrick.cpp`、`d4c.cpp`、`common.cpp`、`synthesis.cpp` に変更を加えており、変更内容は [`third_party/world/README.md`](https://github.com/yh2237/UtauTTS/blob/main/third_party/world/README.md) にまとめています。
