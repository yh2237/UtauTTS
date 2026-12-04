# WORLD

このディレクトリには公式WORLDボコーダーのソーススナップショットを収録しています。解析と合成を高速化するため、UtauTTSで変更を加えています。

次の変更は結果を変えません。

- `src/fft.cpp`: FFT計画の作成ごとに計算していたテーブルを、スレッドごとに1回だけ生成してコピーします。
- `src/harvest.cpp`: F0候補を再計算するとき、同じフレームで窓が同じ候補のスペクトルを使い回します。
- `src/harvest.cpp`: 候補精密化と帯域フィルタのFFT計画・作業配列を1回の解析中に再利用し、零交差の中間配列を省きます。
- `src/cheaptrick.cpp`、`src/d4c.cpp`、`src/common.cpp`: フレームごとに確保していた作業配列を、スレッドごとに確保して使い回します。
- `src/synthesis.cpp`: パルスごとの応答を複数のスレッドで求めます（`SynthesisParallel`）。雑音はパルスの順に作り、応答もパルスの順に足します。スレッド数の上限は `WorldSetMaxThreads` で指定できます。

次の変更は丸め誤差の範囲で結果を変えます（スペクトルの相対差は3.5e-8以下）。

- `src/harvest.cpp`、`src/cheaptrick.cpp`、`src/d4c.cpp`: 窓とリフタのcosとsinを加法定理で順次求めます。
- `src/cheaptrick.cpp`、`src/d4c.cpp`、`src/common.cpp`: 同じ値で繰り返し割る計算を、逆数の掛け算に置き換えます。
- `src/d4c.cpp`: 非周期性を求めるとき、パワースペクトル全体をソートせず、小さいほうの値だけを選びます。
- `src/d4c.cpp`: 非周期性をデシベルから比に戻すとき、`pow` の代わりに `exp` を使います。

Emscriptenのpthreadsを使うビルド（Web版）では、Harvestの帯域フィルタと候補精密化、CheapTrickとD4Cのフレームごとの処理も複数のスレッドで行います。このときCheapTrickとD4Cはフレームごとに乱数の種を変えるため、解析中に加える微小な雑音の並びが逐次処理と変わり、Web版の解析結果はデスクトップ版と一致しません。D4Cはこの雑音に敏感で、3つの録音で試したところ非周期性の値が最大0.18変わりました。

- 上流プロジェクト: https://github.com/mmorise/World
- 取得コミット: `d625e7608ca23a870018f01e7c562ac683d9847f`
- ライセンス: modified BSD（`LICENSE.txt`）

FFT実装の上流許諾は `OOURA-NOTICE.txt` に、`src/world/macrodefinitions.h` が含むMIT通知は `MACRODEFINITIONS-LICENSE.txt` に記載しています。

UtauTTSではこのソースを独自の解析・合成ライブラリとしてビルドします。
