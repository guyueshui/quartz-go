# quartz-go

把 Obsidian vault 转成静态网站的高性能生成器（Quartz v4 风格的 URL 约定 + Obsidian 语法兼容）。单个 Go 二进制，构建期不依赖 Node.js。

- 需求规格：[docs/REQUIREMENTS.md](docs/REQUIREMENTS.md)
- 技术栈与决策：[docs/TECH-STACK.md](docs/TECH-STACK.md)
- 配置示例：[quartz-go.example.yaml](quartz-go.example.yaml)

## 当前状态（M1 已完成）

在目标 vault（469 篇笔记、2.6 MB Markdown、41 MB 附件）上实测：

```
built 857 pages (469 notes, 469 published, 271 assets copied) in 801ms
  links: 857  broken: 9  ambiguous: 0  unpublished: 0  warnings: 1
  phases: scan 6ms, parse 21ms, resolve 10ms, render 673ms, emit 63ms
```

9 条 broken link 均为 vault 中真实不存在的目标（`Geometric-Distribution.md`、示例里的 `[[Internal link|wikilinks]]`、`inbox/appendToInbox.md` 的占位链接等），1 条 warning 指向不存在的 `#Customizations` 标题。

已实现：

- **扫描**：递归扫描、默认忽略 `.git/.obsidian/.trash/node_modules/.quartz-go-cache` 等、用户 glob；读取 `.obsidian/app.json` 的 `strictLineBreaks`；路径 NFC + 大小写不敏感匹配；附件仅拷贝被引用项。
- **Obsidian 语法**：YAML frontmatter（aliases/tags/title/description 等）、`[[wikilink]]` 全部变体（`|alias`、`#heading`、`#^block`、相对路径 `../`、表格内 `\|`）、`![[embed]]`（note / heading 片段 / block、图片/音视频/PDF 及 `\|300x200` 尺寸）、`==高亮==`、`%% 注释 %%`（行内与跨行，代码内不处理）、callout（内置类型、`+/-` 折叠、自定义标题、嵌套）、任务列表、GFM 表格/删除线/自动链接、脚注（引用式）、`$数学$` 与 `$$ 块级 $$`（KaTeX 本地懒加载）、```mermaid```（本地懒加载）、代码高亮（chroma，明暗双主题）、原始 HTML、块 ID `^id`、内联标签 `#tag` + 标签页、标题锚点（github-slugger 风格 + 同文去重 + 按文本回退匹配以兼容 NBSP 等差异）。
- **链接**：按路径/后缀/文件名/别名解析（同目录优先 → 最短路径 → 字典序），输出 broken / ambiguous / unpublished 报告；未发布目标显示为不可点击文本。
- **图**：构建期生成 `graph.json`（节点=页面、边=去重后的链接对、度、顶层目录分组、初始布局）；客户端用 **d3-force 实时力模拟**（电荷斥力 + 弹簧 + 碰撞 + 中心引力）：拖拽节点用 `fx/fy` 钉住并加热模拟（邻接节点随之运动），松手解除钉住、节点被弹簧拉回并继续冷却；加载时带收敛动效；Canvas 2D 渲染（hover 高亮邻接、点击导航、拖拽、滚轮缩放、平移、双击适配）；右侧栏局部图（1 跳）+ 全局图浮层（Esc/点背景关闭）。
- **反向链接**：页面底部按来源分组显示上下文片段；嵌入与嵌入型 Markdown 链接都计入（去重、跳过自引用）。
- **站点**：Quartz v4 风格 URL（见下）；输出 `slug.html`、目录页（`folder/index.md` 内容 + 子页列表）、标签页与 `/tags/` 标签索引页、自动首页、404、`.nojekyll`、静态资源；响应式三栏布局（explorer / 正文 / TOC）、暗色模式、SPA 局部导航（无 JS 退化）；**悬停预览**（对标 Quartz popover）、**页内节点图**（右侧栏局部图 + 全屏全局图浮层，Quartz 风格）、KaTeX 0.19.2、Mermaid 13、d3 7.9.2 与样式内嵌进二进制。
- **CLI**：`qg build`、`qg doctor`、`qg serve`（含 fsnotify watch 重建）、`qg version`；`--profile`、`--json-report`。

尚未实现（按里程碑）：

- **M2**：站内搜索（CJK bigram 倒排）、未链接提及/出链列表、RSS/sitemap/canonical/OG、permalink 与别名重定向页。（全局图 + 局部图已提前完成）
- **M3**：增量缓存与依赖失效（当前每次全量构建，但已很快）、dev server 热刷新（SSE）、`--concurrency`、确定性对拍与基准测试。
- **M4**：`.canvas`、Kanban 看板、属性面板、行内脚注 `^[text]`、`==高亮==` 内嵌格式、Obsidian URI 样式、列表项的块 ID、嵌入内容里重复 heading id 的隔离。
- **后续**：Bases 子集、Excalidraw、模板覆盖。

## 安装与使用

```bash
go build -o qg ./cmd/qg

# 最简：直接指定 vault
./qg build --vault /home/yychi/Documents/learn2live --out public --profile

# 使用配置文件（默认读 ./quartz-go.yaml，也可 --config 指定）
cp quartz-go.example.yaml quartz-go.yaml
./qg build

# 检查死链 / 歧义链接 / 未发布链接
./qg doctor --json-report report.json

# 本地预览 + 文件变更自动重建
./qg serve --port 8080
```

`build` 会先清空输出目录（拒绝把 `/`、vault 或其祖先目录当作输出目录）。

构建需要 C/C++ 编译器（SCSS 编译使用 cgo 的 golibsass/LibSass）：`CGO_ENABLED=1`，系统有 `gcc`/`g++`。

## 可选功能：Canvas 与 Bases

两项功能默认关闭，在 `quartz-go.yaml` 中显式开启：

```yaml
features:
  canvas: true   # .canvas 页面
  bases: true    # .base 页面 + Markdown 内嵌 Base
```

- `.canvas`：Obsidian Canvas JSON 只读渲染（text/file/link/group 节点、边与颜色、内嵌笔记/媒体/PDF），支持平移缩放与全屏。
- `.base`：Bases YAML 子集（table/cards/list 视图、filters、formulas、order、sort、limit）。
- Markdown 笔记中的 ```` ```base ```` 代码块按 Base YAML 渲染为视图（需要 `bases: true`；关闭时保持普通代码块）。
- `![[File.base]]` 与 `![[File.base#View]]` 嵌入 Base 文件并可选视图；多个视图时默认只显示第一个视图，并通过页内标签切换（由前端 JS 处理；无 JS 时仅首个视图可见）。

## Explorer 过滤（对标 Quartz Explorer filterFn）

只影响左侧 explorer 树，不影响页面生成、搜索索引、节点图、附件复制和文件夹列表页。图片等附件本来就不会进入 explorer。

```yaml
explorer:
  include: []        # 可选白名单（非空时只显示命中项）
  exclude:
    - "assets"       # 任意深度名为 assets 的目录/文件
    # - "assets/**"  # 或按 vault 相对路径排除整棵子树
```

匹配规则与 `publish` 一致：含 `/` 的 pattern 匹配 vault 相对路径，不含 `/` 的按 basename 匹配；支持 `*`、`**`、`?`、`[...]`。文件夹命中后整棵子树隐藏；过滤后为空的文件夹（且没有可见 index 页）也会被隐藏。

## 页脚（footer）

```yaml
footer:
  since: 2025
  content: "© {since} - {year} ❤️ Yychi"
```

- `since`：站点起始年份；`content` 留空时，设置了 `since` 就渲染 `© 2025 - 2026`（与当前年份相同时只显示 `© 2025`），未设置 `since` 时保留内置的 quartz-go 页脚。
- `content`：自定义页脚 HTML，原样输出，支持占位符 `{since}`（起始年份，未设置时等于当前年份）、`{year}`（当前年份）、`{years}`（`2025 - 2026`，同年为单个年份）。
- 当前年份取构建时的年份；`footer.since` 不能大于当前年份（`qg build/serve` 启动校验会报错）。

## 自定义样式（SCSS）

内置样式（主题变量、基础样式、callout）用 SCSS 编写，构建时用 LibSass 编译成 `public/static/style.css`。自定义入口是与配置文件同目录的 `custom.scss`（用 `--config` 时是配置所在目录；无配置时是当前工作目录），编译时自动 `@import` 内置变量与 mixin，并排在基础样式之后、主题变量输出之前。

```scss
// 覆盖主题变量（浅色）
$secondary: #0b7285;
$tertiary: #0c8599;
$bodyFont: "Noto Sans SC", "Source Sans Pro", sans-serif;

// 覆盖深色主题变量
$darkmode-secondary: #66d9e8;
$darkmode-tertiary: #99e9f2;

// 引入 Web 字体
@import url("https://fonts.googleapis.com/css2?family=Noto+Sans+SC:wght@400;700&display=swap");

// 自定义 callout：类型、颜色、可选图标/边框/背景
@include callout("idea", #f59e0b);
@include callout("danger-zone", #e03131, $icon: url("data:image/svg+xml,..."));

// 也可以直接写 CSS/SCSS 规则
.callout[data-callout="idea"] {
  --callout-icon: var(--callout-icon-tip);
}
```

- 内置 SCSS 位于 `internal/assets/styles/`：`variables.scss`（主题变量）、`mixins.scss`（callout mixin）、`base.scss`、`callouts.scss`、`theme.scss`、`main.scss`。
- 浅色变量：`$light`、`$lightgray`、`$gray`、`$darkgray`、`$dark`、`$secondary`、`$tertiary`、`$highlight`、`$textHighlight`；深色变量加 `$darkmode-` 前缀（如 `$darkmode-secondary`）。
- 字体变量：`$titleFont`、`$headerFont`、`$bodyFont`、`$codeFont`。
- `@include callout($type, $color, $icon, $border, $bg)`：`$color` 需为 Sass 颜色（hex/rgb）以派生半透明边框/背景；传 `$border`/`$bg` 可覆盖，传 `$icon` 可设置图标（`url(...)` 或 `var(--callout-icon-xxx)`）。自定义 callout 在 Markdown 中直接用 `> [!idea]`。
- 编译使用 LibSass（Go 内置，无 Node 依赖），支持变量、嵌套、mixin、`@import`、map、`@each` 等；不支持 Dart Sass 的 `@use`/`@forward`/`sass:map` 模块语法，自定义文件里用 `@import` 和全局函数（`map-get` 等）。`custom.scss` 里可用 `@import` 引用同目录的其他 SCSS 文件。
- 节点图颜色读取编译出的 CSS 变量，会自动跟随；Mermaid 使用内置 default/dark 主题，代码高亮使用 chroma 的 github/github-dark，需要时在 `custom.scss` 中覆盖对应类。
- **用户静态文件**：配置文件同目录的 `static/` 目录会复制到 `public/static/`（覆盖同名内置文件），适合放字体、图片等。样式表位于 `/static/style.css`，所以字体 URL 相对 `/static/` 写，例如 `url("FZFWZhuZiAOldMinchoR.woff2")`；照搬 Quartz 的 `url("static/...")` 会解析成 `/static/static/...`。
- **自定义 `<head>`**：配置文件同目录的 `custom-head.html`（无配置时是当前工作目录）会原样插入每个页面的 `<head>`，位置在 `<meta name="generator">` 之后、内置字体链接之前。可放 `preconnect`、CDN 字体样式表、meta、统计脚本等，对标 Quartz 的 `head.tsx`。例如引用 CDN 字体：
  ```html
  <link rel="preconnect" href="https://cdn.example" crossorigin="anonymous">
  <link rel="stylesheet" href="https://cdn.example/font/result.css">
  ```
  之后的 `font-family` 在 `custom.scss` 里用该 CDN 定义的字体名即可（CSS `@import` 也能加载字体 CSS，但 `preconnect` 只能放在这里）。
- `./qg serve` 会监听 vault、`custom.scss` 和 `custom-head.html`，修改后自动重建；开发服务器的响应带 `Cache-Control: no-cache`，刷新即可看到新样式。

## URL 约定（对齐 Quartz v4）

- 文件路径 → slug：保留大小写与中文；空白→`-`、`&`→`-and-`、`%`→`-percent`、去掉 `?`/`#`；`.md`/`.html` 扩展名去掉；`_index` 归一为 `index`。
- 页面输出为 `<slug>.html`；`index.md`/`folder/index.md` 对应 `index.html` / `folder/index.html`（URL 上表现为 `/` 与 `/folder/`）。
- 站内链接是相对路径且省略 `.html`，由服务器把 `/path` 映射到 `path.html` 或 `path/index.html`。子路径部署天然可用（相对链接会带上当前子路径）。
- 静态托管：GitHub Pages 等支持无扩展名映射；Nginx 需配置 `try_files $uri $uri.html $uri/ =404;`。`baseUrl` 可带子路径，留给后续 sitemap/canonical 使用；同时深层路径的 404 页面会用它路径部分作为 `<base href>`（未设置时为 `/`），所以子路径部署（如 `https://example.com/quartz/`）时请把 `baseUrl` 设为包含该子路径，否则深层 404 的 CSS/JS 会解析错误。`./qg serve` 本地以站点根路径提供页面，自动把 404 的 base 改写为 `/`。

## 包结构

```
cmd/qg/                  CLI（build / doctor / serve / version）
internal/config/         配置加载、发布过滤（glob + frontmatter 规则）
internal/vault/          vault 扫描、忽略规则、.obsidian/app.json
internal/frontmatter/    YAML frontmatter 拆分
internal/ofm/            goldmark + Obsidian 扩展（wikilink/embed/callout/highlight/math/tag/blockid/comment）
internal/site/           链接解析、反链、标签/目录树、页面渲染与输出
internal/slug/           Quartz 风格 slug/相对链接/anchor 生成
internal/glob/           glob 匹配（支持 **）
internal/assets/         内嵌模板与静态资源（style/app.js/KaTeX/Mermaid）
docs/                    需求与技术栈文档
```

## 开发

```bash
go test ./...
go vet ./...
```

测试覆盖：slug/链接规则、OFM 语法（callout、注释、高亮、数学、heading id、块 ID、标签、脚注、表格内 wikilink）、frontmatter、发布过滤、以及一个覆盖链接解析/嵌入/反链/标签页/目录页/草稿过滤的端到端 fixture。
