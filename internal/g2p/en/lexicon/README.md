# 同梱英語発音辞書

## CMUdict

出典: https://github.com/cmusphinx/cmudict

Revision: `74790861f652b15e4ac49015a90074ad62a27690`

展開後のSHA-256: `286782f036cd341701058943e0615475c8d543ff1ead5b9ddaafd095a352d66a`

`cmudict.dict.gz` は原文を変更せずgzip圧縮した辞書です。実行時は基本の発音を選び、母音の強勢を保持します。Goバイナリへ埋め込むため、ビルド時や実行時のダウンロードは不要です。

利用条件は [LICENSE](LICENSE) と配布物の `licenses/Go/CMUDICT-LICENSE.txt` を参照してください。

更新時はCMUdictリポジトリを取得して対象のrevisionへ切り替え、UtauTTSのルートから `go run ./cmd/tools/import-cmudict <checkout>`（`<checkout>` はCMUdictの作業ディレクトリ）を実行してください。辞書とライセンスに加え、この出典情報も更新します。

## Misaki (us_gold, us_silver)

`us_gold.json.gz`と`us_silver.json.gz`は、[misaki](https://github.com/hexgrad/misaki) の米国英語辞書 `misaki/data/us_gold.json`と`us_silver.json`（Apache License 2.0）をgzipで圧縮したものです。英語の読みでは`us_gold.json.gz`をCMUdictより先に参照し、参照照合では両方を使います。

Revision: `fba1236595f2d2bf21d414ba6e57d25256afada3`

展開後のSHA-256: `us_gold.json`は`dc414872a49a28ae6c141463d502fd945f3b2fde040484fdc47d00cc4612686f`、`us_silver.json`は`de8f67be911bb6c659187b4a65fd966b6a30e56350e0f790d763210b053ac475`
