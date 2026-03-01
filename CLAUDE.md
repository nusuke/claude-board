# claude-board

Claude Code のセッション状態をダッシュボード表示する CLI ツール。

## ビルド・実行

```bash
make build     # ./claude-board にビルド
make install   # $GOPATH/bin にインストール
make test      # テスト実行 (-race -count=1)
make lint      # golangci-lint 実行
make fmt       # goimports + go fmt
```

## ファイル構成

| ファイル | 役割 |
|---------|------|
| `main.go` | エントリポイント、cobra コマンド定義 |
| `hook.go` | Claude Code hook イベントハンドラ |
| `registry.go` | セッション管理（JSON ファイル + flock） |
| `display.go` | ダッシュボード TUI 表示 |
| `log.go` | プロンプトログ（JSONL + ローテーション） |
| `notify.go` | macOS 通知 |
| `stats.go` | 統計表示 |

## 開発ワークフロー

コードを変更したら、以下を必ず実行して問題がないことを確認すること。

1. `make fmt` — コードフォーマット
2. `make lint` — 静的解析（エラー 0 件になるまで修正）
3. `make test` — テスト（全件パスするまで修正）

- lint やテストが失敗した場合は、自分で修正してから再実行する
- 「あとで直す」「ユーザーに任せる」は不可。必ずパスさせてから完了とする

## コーディング規約

- `golangci-lint run ./...` がエラー 0 件であること
- 設定は `.golangci.yml` を参照
- エラーは必ずチェックする（`errcheck`）
- import は goimports で自動整列（stdlib / external / local の 3 グループ）
- テストファイルは `*_test.go` に配置し、`package main` で書く
