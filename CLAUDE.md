# Claude Code ルール

## コマンド実行ルール（厳守）

- **絶対にユーザーに approve を求めない**
- approve が発生する原因を理解し、回避すること

### approve が発生する原因
1. `/tmp` や他のディレクトリへのファイルリダイレクト (`> file`, `>> file`)
2. `awk`, `grep`, `sed`, `sort`, `uniq` を Bash で使用
3. 複雑なパイプライン処理
4. 新しいコマンドパターン

### 許可済みの安全なパターン
- `go test -v -run ... 2>&1 | head -N`
- `go test -v -run ... 2>&1 | tail -N`
- `go build ./...`
- `go run file.go`
- `ls -la directory`
- `head -N file`
- `tail -N file`
- `git status`, `git diff`, `git add`, `git commit`

### 禁止パターン（approve が発生する）
- `command > /tmp/file` （リダイレクト禁止）
- `command | awk '...'` （Bash での awk 禁止）
- `command | grep pattern` （Bash での grep 禁止 → Grep ツールを使用）
- `command | sort | uniq -c` （複雑なパイプ禁止）

### 代替手段
- テキスト検索 → Grep ツールを使用
- ファイル読み込み → Read ツールを使用
- ファイル書き込み → Write ツールを使用
- パターンマッチ → Glob ツールを使用

## デバッグコードのルール（厳守）

- **デバッグ用のコードは必ず `_tmp/` ディレクトリにファイルとして書き出すこと**
- `go run -e '...'` のようなインラインコードは禁止
- 正しい方法:
  1. `_tmp/debug_xxx.go` にデバッグコードを Write ツールで書き出す
  2. `go run _tmp/debug_xxx.go` で実行する
- テスト出力も `_tmp/` に保存: `go test ... 2>&1 | tee _tmp/output.txt`
