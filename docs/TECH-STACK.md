# 技术栈评估与建议

> 版本：v1.0（决策已确认）｜配套文档：`docs/REQUIREMENTS.md`
> 说明：本文第 1–6 节是选型与已确认决策记录，保留原文；实际落地的包结构、前端形态与尚未兑现的工程项见文末「8. 当前实现现状（2026-12-30 按代码核对）」。

## 1. 结论

**推荐：Go 写核心与构建器 + TypeScript（仅开发期，构建产物预打包并 embed 进二进制）写少量浏览器端增强。**

- Go 足够快：目标 vault 只有 469 篇、约 2.6 MB Markdown，解析和渲染的压力远小于 Quartz 现在花在 JS 管线、语法高亮、OG 图生成上的开销。用 Go 把冷构建压到 1 秒以内是合理目标。
- Go 的开发效率最高：从「全部兼容 Obsidian 语法」这个真正的工作量出发，Go 能在最短时间内把链接解析、OFM 扩展、反链、增量缓存这些正确性难的事情做完做稳。
- Rust 是合格备选：若你更看重极限性能、内存安全与类型系统，愿意接受更慢的迭代速度，选 Rust 也成立。
- C++ **不建议**：能做，但在本项目里性能优势没有实际收益，复杂度、内存安全、跨平台构建、Markdown 生态碎片化的代价远大于收益。

## 2. 三个候选的横向对比

| 维度 | Go | Rust | C++ |
|---|---|---|---|
| 达到性能目标（≤2s 冷构建） | 轻松 | 轻松，略快 | 轻松，略快 |
| 从零到功能完整的速度 | 最快 | 中 | 慢 |
| Markdown 解析生态 | goldmark（CommonMark/GFM 完备、AST 可扩展） | pulldown-cmark / markdown-rs / comrak | cmark-gfm / md4c |
| YAML | gopkg.in/yaml.v3 | serde_yaml（或 serde_yaml_ng） | yaml-cpp / fyaml |
| 模板 | html/template（内置）；可选 templ | askama / minijinja / maud | inja（功能弱）/ 自写 |
| 语法高亮 | chroma（写 Go，构建期） | syntect / tree-sitter | 需自行选型（Lexilla/tree-sitter/自写） |
| 并发 | goroutine + worker pool，简单 | rayon / tokio | std::thread / TBB |
| 文件监控 | fsnotify | notify | inotify/FSEvents/ReadDirectoryChangesW 自行封装 |
| 单二进制/部署 | go:embed，原生支持 | 原生支持 | 原生，但依赖与构建更繁琐 |
| 编译/迭代速度 | 快 | 较慢（大项目明显） | 慢 |
| 内存安全与踩坑 | GC，安全 | 编译期安全 | 手动管理，风险最高 |
| 风险 | 低 | 中 | 高 |

### 2.1 为什么慢不在「语言」

Quartz v4 慢，大概率不是 Node 解析 Markdown 本身慢（469 篇 2.6 MB 对任何 V8 解析器都不算大），而是：

1. unified/remark/rehype 逐插件多趟 AST 遍历，插件多时每篇成本叠加；
2. Shiki 语法高亮初始化与词典加载（全量高亮）；
3. `CustomOgImages` 之类的图片生成（satori + resvg，非常吃 CPU）；
4. 全量扫描/拷贝附件（vault 里还有 2600+ 文件、41 MB 资源，甚至有 python 工程）；
5. FlexSearch 搜索索引、esbuild 打包、以及可能的 SPA 构建开销。

也就是说：换任何编译型语言，只要把上面这些换成「构建期一次性、按需、并行、可缓存」，速度瓶颈就消失了。Go 与 Rust、C++ 的差距在这个数据量下是毫秒到几百毫秒级别，用户感知不到；**正确性和开发速度的差异才是决定性的**。

## 3. 推荐方案细节（Go）

### 3.1 语言与依赖

| 用途 | 选型 | 说明 |
|---|---|---|
| 语言 | Go 1.27+（本机已装 1.27.3） | 单二进制、goroutine、编译快 |
| Markdown | `yuin/goldmark` + 自研 OFM 扩展 | CommonMark/GFM 基础，扩展 wikilink/embed/callout/highlight/comment/blockid/math/footnote |
| YAML | `gopkg.in/yaml.v3` | frontmatter、配置 |
| 模板 | `html/template`（首版）；可选 `a-h/templ` | 组件化可先用模板片段；templ 后期如需要类型安全可换 |
| 语法高亮 | `alecthomas/chroma/v2` | 构建期输出带 class 的 HTML，200+ 语言 |
| 文件监控 | `fsnotify/fsnotify` | watch 模式 |
| 哈希 | `cespare/xxhash/v2` | 缓存 key |
| 压缩 | `klauspost/compress`（br/zstd 可选） | 预压缩资源 |
| 测试 | 标准 `testing` + golden 文件 | 性能基准用 `testing.B` |
| 前端 | TypeScript + esbuild，无框架；产物提交/embed | Node 只在开发期改前端时用 |

### 3.2 模块划分（建议）

```
quartz-go/
├── cmd/qg/main.go            # CLI 入口
├── internal/
│   ├── vault/                # 扫描、忽略规则、.obsidian 配置、增量检测
│   ├── frontmatter/          # YAML 解析与属性类型
│   ├── markdown/             # goldmark 配置 + OFM 扩展（inline/block parser、AST transformer）
│   ├── linkresolve/          # 链接解析、别名、附件、歧义/死链报告
│   ├── model/                # Doc / Site / Graph / Backlinks / Tags 数据模型
│   ├── render/               # 页面组件（模板）、TOC、反链区、属性区
│   ├── emit/                 # HTML/附件/sitemap/rss/重定向/404 输出
│   ├── search/               # CJK bigram 分词、倒排索引、分片
│   ├── graph/                # 建图、确定性力导向布局（并行）
│   ├── server/               # dev server、SSE 热刷新
│   └── cache/                # manifest、哈希、依赖失效
├── web/                      # TS/JS/CSS 源（dev 用 esbuild 打包到 internal/assets/dist）
├── testdata/                 # 黄金样本、10k 篇合成 vault 生成器
└── docs/
```

### 3.3 关键技术点

- **OFM 解析**：goldmark 的 inline/block parser 可扩展；wikilink/embed/`==`/数学/注释作为自定义 parser；callout 用 AST transformer 改写 blockquote；链接解析统一在 AST 阶段完成，渲染阶段只替换 href。注意表格单元格内的 `\|` 转义与 wikilink 的交互，write 专门用例。
- **两阶段链接解析**：先收集全部文档与锚点（含 heading/block/alias），再统一解析链接；解析结果入内存索引（`linkIndex`），同时产出反链、图边、歧义/死链报告。两遍都比一趟「边解析边查」更稳。
- **构建期确定性布局**：用固定种子做力导向（Fruchterman–Reingold / 简化 ForceAtlas2），goroutine 并行计算，组件间同步固定。客户端只渲染、交互，不在首屏跑完整模拟。
- **搜索**：构建期把每篇切成「ASCII 词 + CJK 二元组」，建倒排并分片；客户端做查询与排序。中文不必引入分词词典。
- **增量缓存**：`manifest.json` 记录每个文件的 hash、解析器版本、依赖集合；重建时计算差集并传播失效（反链页、转写页、标签页、图数据、搜索分片）。用「增量结果 == 全量结果」的对拍测试兜底。
- **前端**：无框架 vanilla TS；样式用 CSS 自定义属性做明暗主题；KaTeX/Mermaid/d3 类库只在需要时懒加载；所有资源随二进制分发，不依赖 CDN。
- **Obsidian 真实行为校准**：写一个极小的 Obsidian 插件（只在开发机上运行一次），导出 `metadataCache.resolvedLinks`、`getBacklinksForFile`、heading/block 缓存，作为 ground truth JSON，跟我们的解析结果逐条比对。这能把「Obsidian 语义」从猜变成测。

### 3.4 性能工程清单（落地时逐项执行）

1. 解析/渲染 worker pool 吃满核；输出顺序单独排序保证确定性。
2. 每文件只读一次，避免 `unified` 式多趟 AST 重写；热路径零正则、零反射。
3. 模板预解析（ParseFS 一次，Execute 多次），复用 buffer / bytes.Buffer pool。
4. 语法高亮与图片处理按需、可缓存；无代码块的页面不触发高亮初始化。
5. 附件按引用拷贝；hash 未变不重拷；可选硬链接/复制策略。
6. 资源预压缩（br/gzip）后 embed，开发服务器直出压缩结果。
7. 客户端资源按页面拆分，KaTeX/Mermaid 只在需要的页面加载。
8. `--profile` 内置阶段耗时、Top N 慢文件，避免后期盲猜。

## 4. Rust 方案（备选）

- **crate 选型**：`pulldown-cmark`（事件流可扩展，但复杂 OFM inline 需自研）、`markdown-rs`（mdast，结构清晰）、`comrak`（GFM 扩展 API 好）；`serde_yaml`；模板 `askama` 或 `minijinja`；高亮 `syntect`（主题多）或 `tree-sitter`；监控 `notify`；并行 `rayon`；服务 `axum`/`tiny_http`；`lz-str` 用于 Excalidraw 解压；`include_str!/rust-embed` 打包前端。
- **优点**：极限性能、无 GC、内存可控、单二进制、类型系统适合复杂 AST 转换。
- **代价**：编译等待、生命周期/AST 变换样板代码、模板与 HTML 组件生态不如 Go 顺手；同等功能预计开发时间约为 Go 的 1.3–2 倍。
- **适合**：你本人更熟 Rust，或希望这项工具长期作为一个「性能标杆」项目来维护。

## 5. C++ 方案（不推荐）

- 解析：`cmark-gfm` 或 `md4c`（C 库，均可扩展但 OFM 全部要自己写）；YAML：`yaml-cpp`；JSON：`nlohmann/json`；模板：`inja`（或自己写）；HTTP：`cpp-httplib`；监控：Linux `inotify`，跨平台需再封 Windows/macOS 接口。
- 优点：性能上限最高、二进制可控。
- 代价：链接解析/AST 变换阶段的内存管理与移动语义样板多；字符串/Unicode（中文路径、NFC 归一化）处理更容易踩坑；跨平台构建与 CI 更麻烦；安全（HTML 转义、路径穿越）要更小心。
- 结论：除非你打算把它做成 C++ 性能练习项目，否则不划算。

## 6. 已确认的技术决策（2026-12-26）

| 编号 | 决策 |
|---|---|
| T1 | 主语言 **Go**；Rust 作为必要时可启用的备选；C++ 不采用。 |
| T2 | 允许开发期用 Node/esbuild 打包前端，运行期不需要 Node；产物提交并 embed。 |
| T3 | 前端无框架 vanilla TS/JS + CSS 变量；Mermaid/KaTeX 本地自托管、按需加载。 |
| T4 | 数学渲染器 **KaTeX**（本地自托管、懒加载）。 |
| T5 | 全局图：构建期确定性布局 + 客户端 Canvas/WebGL 渲染。 |
| T6 | 搜索：自研倒排（CJK bigram + ASCII 词），构建期生成分片索引。 |
| T7 | HTML 模板用 `html/template`。 |
| T8 | 代码高亮：构建期 chroma。 |

## 7. 下一步（原始计划，保留）

1. M1：搭骨架 + OFM 解析 + 链接解析 + 静态输出 + 黄金样本。
2. 用同一台机器测一次 Quartz v4 基线耗时，作为性能对比起点。
3. M2–M3：反链/图/搜索/增量/SPA/性能压测。

现状见下一节：第 1、3 项的大部分功能已经落地，第 2 项的基线测量与黄金样本对比仍未做。

## 8. 当前实现现状（2026-12-30 按代码核对）

### 8.1 实际依赖与版本

- Go `1.27.3`（`go.mod`）。
- `github.com/yuin/goldmark v1.8.8`（GFM + `extension.Footnote` 引用式脚注）；`gopkg.in/yaml.v3`；`github.com/alecthomas/chroma/v2 v2.27.0`；`github.com/bep/golibsass v1.2.0`（cgo LibSass，需要 C/C++ 编译器）；`github.com/fsnotify/fsnotify v1.10.1`；`golang.org/x/text v0.45.0`（NFC 归一）。
- 前端不是 TS/esbuild 构建产物：`internal/assets/static/` 里是手写 vanilla JS（`app.js`、`qg-core.js`、`qg-theme.js`、`qg-media.js`、`qg-preview.js`、`qg-search.js`、`qg-graph.js`、`qg-ui.js`、`qg-spa.js`）与第三方库（KaTeX 0.19.2、Mermaid 13.0.0、d3 7.9.2），全部通过 `go:embed` 打包；没有 `web/` 目录与打包步骤。
- 模板是 `internal/assets/templates/note.html`（单个 `html/template`），样式 `internal/assets/styles/*.scss` 在构建期编译。

### 8.2 实际包结构（与 3.2 的建议划分对照）

| 3.2 建议 | 实际 |
|---|---|
| `cmd/qg/main.go` | 存在；`build`/`doctor`/`serve`/`version`、静态文件服务与 fsnotify watch 都在这里 |
| `internal/vault/` | 存在：扫描、忽略、`.obsidian/app.json`（只消费 `strictLineBreaks`） |
| `internal/frontmatter/` | 存在：YAML 拆分 |
| `internal/markdown/` | 实际名为 `internal/ofm/`：goldmark 扩展（wikilink/embed/highlight/math/tag/callout/footnote/blockid/comment）、嵌入 id 隔离（`html_ids.go`） |
| `internal/linkresolve/`、`model/`、`render/`、`emit/` | 合并为 `internal/site/`：链接解析、反链、标签/目录、页面渲染与输出、doctor、Canvas、Bases |
| `internal/search/` | 未独立：`internal/site/search.go` 生成 `contentIndex.json`，搜索匹配在前端 `qg-search.js` |
| `internal/graph/` | 未独立：`internal/site/graph.go` 构建图与确定性布局 |
| `internal/server/` | 未独立：`serve` 在 `cmd/qg/main.go`，无 SSE |
| `internal/cache/` | 未实现（无增量缓存） |
| 其他 | `internal/slug/`、`internal/glob/`、`internal/config/`、`internal/assets/` |

### 8.3 三阶段落地对照

- 「两阶段链接解析」「构建期确定性布局」「构建期 chroma」「KaTeX/Mermaid 按需加载」「附件按引用拷贝」：已实现。
- 「搜索：构建期倒排 + 客户端排序」：实际是**没有倒排**的全量 `contentIndex.json`（每页 slug/url/title/tags/content），客户端做子串匹配与打分。
- 「增量缓存：manifest + 依赖失效」：**未实现**；watch 与 `serve` 每次全量构建。
- 「性能工程清单」：worker pool（`runtime.NumCPU()`）已用于解析与渲染；模板 ParseFS 一次复用；`--profile` 有阶段耗时；**无**最慢文件 Top N、无预压缩 embed 资源、无基准测试（`go test -bench` 结果为 0 个）。
- 「Obsidian 真实行为校准」：未见 Obsidian 插件导出的 ground truth 测试；已有单元测试 77 个（`internal/site`）+ 35 个（`internal/ofm`）+ 其他包的测试与端到端 fixture。
- 「下一步」中的 M2–M3 功能状态与未做项：详见 `docs/REQUIREMENTS.md` 第 12 节。
