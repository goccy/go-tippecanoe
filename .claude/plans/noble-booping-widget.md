# Go-Tippecanoe 移植プロジェクト実装計画

## 現在のタスク: パッケージリネーム + Golden Test 実装

### タスク概要

1. `input` パッケージを `encoding` にリネーム
2. tippecanoe-cpp/tests から全71ディレクトリを testdata にコピー
3. `tippecanoe_test.go` に Golden Test を実装（ライブラリ関数を直接呼び出し）

---

## 1. パッケージリネーム: input → encoding

### 変更対象ファイル

**ディレクトリ移動:**
```
input/geojson/   → encoding/geojson/
input/csv/       → encoding/csv/
input/geobuf/    → encoding/geobuf/
```

**インポート更新が必要なファイル:**
- `tippecanoe.go` (1箇所)
  - `"github.com/goccy/go-tippecanoe/input/geojson"` → `"github.com/goccy/go-tippecanoe/encoding/geojson"`

### 手順

1. `mv input encoding` でディレクトリリネーム
2. `tippecanoe.go` のインポートパスを更新
3. `go mod tidy` を実行
4. `go build ./...` で確認

---

## 2. テストデータのコピー

### コピー元・コピー先

```
tippecanoe-cpp/tests/ → testdata/
```

### コピー対象 (71ディレクトリ)

すべてのディレクトリをコピー。ただし以下は除外:
- `make-filter-test` (スクリプト)
- `testdata/` (不要なサブディレクトリ)

### コマンド

```bash
# 既存の testdata を削除
rm -rf testdata

# tippecanoe-cpp/tests からコピー
cp -r tippecanoe-cpp/tests testdata

# 不要なファイルを削除
rm -f testdata/make-filter-test
rm -rf testdata/testdata
```

---

## 3. Golden Test 実装

### 3.1 テスト設計方針

- `tippecanoe_test.go` にテストを追加
- **ライブラリ関数を直接呼び出し**（CLI や exec.Command は使用禁止）
- 出力タイルを JSON にデコードして期待値と比較

### 3.2 必要な新しいコンポーネント

#### `mvt/json.go` - MVTをJSON形式に変換

```go
// DecodedOutput represents the JSON format of decoded tiles
type DecodedOutput struct {
    Type       string                 `json:"type"`
    Properties map[string]string      `json:"properties"`
    Features   []DecodedTileOutput    `json:"features"`
}

type DecodedTileOutput struct {
    Type       string                 `json:"type"`
    Properties TileProperties         `json:"properties"`
    Features   []DecodedLayerOutput   `json:"features"`
}

// ToJSON converts decoded tiles to the same JSON format as tippecanoe-decode
func (t *Tile) ToJSON(z, x, y int) *DecodedTileOutput
```

#### `mbtiles/decode.go` - MBTilesからデコードしたJSONを生成

```go
// DecodeToJSON decodes all tiles and returns the JSON representation
func (r *Reader) DecodeToJSON(excludeFields []string) (*mvt.DecodedOutput, error)
```

### 3.3 テスト実装例

```go
// tippecanoe_test.go

func TestGolden(t *testing.T) {
    // testdata 内の各ディレクトリをテスト
    entries, _ := os.ReadDir("testdata")
    for _, entry := range entries {
        if !entry.IsDir() {
            continue
        }
        testDir := entry.Name()
        t.Run(testDir, func(t *testing.T) {
            runGoldenTest(t, testDir)
        })
    }
}

func runGoldenTest(t *testing.T, testDir string) {
    // 1. 入力ファイルを読み込み
    inputPath := filepath.Join("testdata", testDir, "in.json")

    // 2. 期待値ファイルを列挙
    outDir := filepath.Join("testdata", testDir, "out")
    expectedFiles, _ := filepath.Glob(filepath.Join(outDir, "*.json"))

    for _, expectedFile := range expectedFiles {
        // 3. ファイル名からオプションを解析
        opts := parseOptionsFromFilename(expectedFile)

        // 4. ライブラリでタイル生成
        tmpOutput := t.TempDir() + "/out.mbtiles"
        opts.Output = tmpOutput
        opts.Force = true

        err := Generate([]string{inputPath}, opts)
        if err != nil {
            t.Fatalf("Generate failed: %v", err)
        }

        // 5. 出力をJSONにデコード
        reader, _ := mbtiles.OpenReader(tmpOutput)
        actual, _ := reader.DecodeToJSON([]string{"generator"})

        // 6. 期待値を読み込み
        expected := loadExpected(expectedFile)

        // 7. 比較
        if diff := compareGolden(expected, actual); diff != "" {
            t.Errorf("Golden mismatch:\n%s", diff)
        }
    }
}

// parseOptionsFromFilename parses tippecanoe options from filename
// e.g., "-z3_-B0.json" → Options{MaxZoom: 3, Buffer: 0}
func parseOptionsFromFilename(filename string) *Options
```

### 3.4 ファイル名からオプション解析

ファイル名は URL エンコードされたオプション:
- `_` = 空白（引数区切り）
- `%20` = スペース
- `%2f` = `/`
- `%3a` = `:`

例:
- `-z3_-B0.json` → `-z3 -B0`
- `-z20_-Z20.json` → `-z20 -Z20`

### 3.5 比較ロジック

#### 基本方針: JSON文字列の一致を目指す

**Step 1: JSON文字列比較（推奨）**
1. 期待値JSONと生成JSONを両方読み込む
2. **順序の正規化**: フィーチャー配列をソートして順序問題を解消
   - tiles を `zoom, x, y` でソート
   - layers を `layer` 名でソート
   - features を properties の値でソート
3. JSON文字列として比較

```go
func normalizeJSON(data []byte) ([]byte, error) {
    var decoded DecodedOutput
    if err := json.Unmarshal(data, &decoded); err != nil {
        return nil, err
    }

    // Sort tiles by z, x, y
    sort.Slice(decoded.Features, func(i, j int) bool {
        ti, tj := decoded.Features[i], decoded.Features[j]
        if ti.Properties.Zoom != tj.Properties.Zoom {
            return ti.Properties.Zoom < tj.Properties.Zoom
        }
        if ti.Properties.X != tj.Properties.X {
            return ti.Properties.X < tj.Properties.X
        }
        return ti.Properties.Y < tj.Properties.Y
    })

    // Sort features within each layer
    for _, tile := range decoded.Features {
        for _, layer := range tile.Features {
            sortFeaturesByProperties(layer.Features)
        }
    }

    return json.Marshal(decoded)
}
```

**Step 2: struct比較（フォールバック）**

JSON文字列比較が困難な場合のみ、go-cmpによるstruct比較を検討:

```go
import "github.com/google/go-cmp/cmp"

// 注意: 期待値の全フィールドが正しくmappingされることを確認
type DecodedOutput struct {
    Type       string            `json:"type"`
    Properties OutputProperties  `json:"properties"`
    Features   []TileOutput      `json:"features"`
}

// すべてのフィールドを明示的に定義し、情報落ちを防ぐ
type OutputProperties struct {
    AntimeridianAdjustedBounds string `json:"antimeridian_adjusted_bounds"`
    Bounds                     string `json:"bounds"`
    Center                     string `json:"center"`
    Description                string `json:"description"`
    Format                     string `json:"format"`
    GeneratorOptions           string `json:"generator_options"`
    JSON                       string `json:"json"`
    MaxZoom                    string `json:"maxzoom"`
    MinZoom                    string `json:"minzoom"`
    Name                       string `json:"name"`
    TippecanoeDecisions        string `json:"tippecanoe_decisions"`
    Type                       string `json:"type"`
    Version                    string `json:"version"`
}

// 比較時に無視するフィールドを指定
opts := cmp.Options{
    cmpopts.IgnoreFields(OutputProperties{}, "GeneratorOptions", "Name", "Description"),
}
if diff := cmp.Diff(expected, actual, opts); diff != "" {
    t.Errorf("mismatch:\n%s", diff)
}
```

**重要な注意事項:**
- struct定義時、期待値JSONの全フィールドを漏れなく定義すること
- `json.Unmarshal` 後に情報が落ちていないか検証すること
- 未知のフィールドがある場合は `map[string]any` を併用して検出

---

## 4. 実装ファイル一覧

| ファイル | 変更内容 |
|---------|---------|
| `encoding/` | `input/` からリネーム |
| `tippecanoe.go` | インポートパス更新 |
| `mvt/json.go` | 新規: MVT→JSON変換 |
| `mbtiles/decode.go` | 追加: DecodeToJSON メソッド |
| `tippecanoe_test.go` | 追加: Golden Test 実装 |
| `testdata/` | 全71ディレクトリをコピー |

---

## 5. 検証手順

```bash
# 1. ビルド確認
go build ./...

# 2. リント
make lint

# 3. 全テスト実行
make test

# 4. Golden Test のみ実行
go test -v -run TestGolden ./...
```

---

## パッケージ構成（更新後）

```
go-tippecanoe/
├── cmd/
│   ├── tippecanoe/           # メインCLI (go-flags使用)
│   ├── tippecanoe-decode/    # タイルデコーダCLI
│   ├── tippecanoe-enumerate/ # タイル列挙CLI
│   ├── tile-join/            # タイル結合CLI
│   └── tippecanoe-overzoom/  # オーバーズームCLI
├── geometry/                  # ジオメトリ演算
│   ├── draw.go               # draw構造体、drawvec
│   ├── clip.go               # クリッピング処理
│   ├── simplify.go           # Douglas-Peucker, Visvalingam
│   ├── polygon.go            # ポリゴン演算
│   └── projection.go         # 座標変換
├── mvt/                       # Mapbox Vector Tile
│   ├── tile.go, layer.go, feature.go, value.go
│   ├── encoder.go            # MVT エンコード
│   ├── decoder.go            # MVT デコード
│   └── json.go               # MVT → JSON 変換 (新規)
├── mbtiles/                   # MBTiles出力 (SQLite)
├── pmtiles/                   # PMTiles出力
├── dirtiles/                  # ディレクトリタイル出力
├── encoding/                  # 入力パーサー (旧: input)
│   ├── geojson/
│   ├── geobuf/
│   └── csv/
├── serial/                    # シリアライゼーション
├── filter/                    # フィルタ評価器
├── tile/                      # タイル生成エンジン
├── tippecanoe.go             # ライブラリエントリーポイント
├── tippecanoe_test.go        # Golden Test を含む
└── testdata/                  # 全71テストディレクトリ
```

---

## 参考: 完了済みフェーズ

Phase 1〜6 は完了済み。以下は参考情報として残す。

### Phase 1〜5: 基本実装（完了）

- geometry/, mvt/, mbtiles/, pmtiles/, dirtiles/, serial/, filter/, tile/ パッケージ実装済み
- cmd/tippecanoe, cmd/tippecanoe-decode, cmd/tippecanoe-enumerate, cmd/tile-join, cmd/tippecanoe-overzoom 実装済み

### Phase 6: パフォーマンス最適化（完了）

- tile/parallel.go: ワーカープール、sync.Pool、空間インデックス
- encoding/geojson/stream.go: ストリーミングパーサー

---

## 成功指標

- 全71テストディレクトリのテスト通過
- `make lint` と `make test` が通過すること
