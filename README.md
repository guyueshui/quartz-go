# quartz-go

把 Obsidian vault 转成静态网站的高性能生成器（Quartz v4 风格的 URL 约定 + Obsidian 语法兼容）。单个 Go 二进制，构建期不依赖 Node.js。

- 需求规格：[docs/REQUIREMENTS.md](docs/REQUIREMENTS.md)
- 技术栈与决策：[docs/TECH-STACK.md](docs/TECH-STACK.md)
- 配置示例：[quartz-go.example.yaml](quartz-go.example.yaml)

## 当前状态

M1 之后又完成了站内搜索、悬停预览、SPA 导航、标签节点图，以及 Canvas / Bases 两项可选功能。下面是在目标 vault（`/home/yychi/Documents/learn2live`，启用 Canvas/Bases、带本地 `quartz-go.yaml` 过滤规则）上的采样输出，仅作性能量级参考，会随 vault、配置与代码变化：

```
built 788 pages (383 notes, 383 published, 148 assets copied) in 1180ms
  links: 789  broken: 12  ambiguous: 0  unpublished: 0  warnings: 6
  phases: scan 10ms, parse 16ms, resolve 6ms, render 627ms, emit 75ms
```

12 条 broken link 均为 vault 中真实不存在、或被配置排除/忽略的目标（`Geometric-Distribution.md`、示例里的 `[[Internal link|wikilinks]]`、`inbox/appendToInbox.md` 的占位链接、`../work/...`、`求职/ToLearn.md` 等）；6 条 warning 包括 3 条不存在的标题锚点（如 `README.md#Customizations`）、1 条不存在的块引用、2 条指向笔记的图片语法。`qg doctor` 另外报告 12 条坏图片与 3 条坏标题锚点。

已实现（按代码核对）：

- **扫描**：递归扫描、默认忽略 `.git/.obsidian/.trash/node_modules/.quartz-go-cache` 等、用户 glob；读取 `.obsidian/app.json` 的 `strictLineBreaks`；路径 NFC + 大小写不敏感匹配；附件仅拷贝被引用项。
- **Obsidian 语法**：YAML frontmatter（aliases/tags/title/description 等）、`[[wikilink]]` 全部变体（`|alias`、`#heading`、`#^block`、相对路径 `../`、表格内 `\|`）、`![[embed]]`（note / heading 片段 / block、图片/音视频/PDF 及 `\|300x200` 尺寸）、`==高亮==`、`%% 注释 %%`（行内与跨行，代码内不处理）、callout（内置类型、`+/-` 折叠、自定义标题、嵌套）、任务列表（`[ ]`/`[x]` 复选框，其他状态按普通文本）、GFM 表格/删除线/自动链接、脚注（引用式）、`$数学$` 与 `$$ 块级 $$`（KaTeX，仅含公式的页面在 `<head>` 引用，SPA/预览中由前端补加载）、```mermaid```（仅含 mermaid 的页面引用脚本，SPA/预览中补加载）、代码高亮（chroma，明暗双主题）、原始 HTML、块 ID `^id`（段落末尾，输出 `id="^id"`）、内联标签 `#tag` + 标签页、标题锚点（github-slugger 风格 + 同文去重 + 按文本回退匹配以兼容 NBSP 等差异）。
- **链接**：按路径/后缀/文件名/别名解析（歧义时同目录优先 → 目录层级浅 → 路径短 → 字典序），输出 broken / ambiguous / unpublished 报告；未发布目标显示为不可点击文本。
- **图**：构建期生成 `graph.json`（节点=页面 + 标签节点，边=去重后的无向链接对、度、顶层目录分组、确定性初始布局；超过 1200 个节点改用网格布局；`graph.showTags` / `graph.removeTags` 控制标签节点）；客户端用 **d3-force 实时力模拟**（电荷斥力 + 弹簧 + 碰撞 + 中心引力）：拖拽节点用 `fx/fy` 钉住并加热模拟（邻接节点随之运动），松手解除钉住、节点被弹簧拉回并继续冷却；加载时带收敛动效；Canvas 2D 渲染（hover 高亮邻接、点击导航、拖拽、滚轮缩放、移动端双指 pinch 缩放、平移、双击适配）。右侧栏局部图（1 跳）+ 全局图浮层都有 `+` / `−` / 重置按钮（原生 button，`aria-label` 本地化）；全局图浮层是 `role=dialog aria-modal=true`（打开时主区域 `inert`、焦点移入关闭按钮、Tab 循环、Esc 或点背景关闭并恢复焦点）；局部图 canvas 本身不可聚焦（仅 `+`/`−`/重置按钮进入 Tab 顺序），画布内交互靠指针/触摸；全局图额外做对话框焦点管理。
- **反向链接**：右侧栏按来源分组列出反向链接（只显示来源页标题链接，去重后按来源标题排序）；嵌入、嵌入型 Markdown 链接与 Markdown 内链都计入（跳过自引用）。
- **站点**：Quartz v4 风格 URL（见下）；输出 `slug.html`、目录页（`folder/index.md` 内容 + 子页列表）、标签页与 `/tags/` 标签索引页、自动首页、404、`.nojekyll`、favicon、静态资源；响应式三栏布局（explorer / 正文 / 右侧栏：TOC、反链、局部图）、暗色模式、SPA 局部导航（无 JS 退化）；**悬停预览**（对标 Quartz popover，约 120ms 延迟，`data-no-popover` 可禁用）、**页内节点图**（右侧栏局部图 + 全屏全局图浮层，Quartz 风格）；KaTeX 0.19.2、Mermaid 13.0.0、d3 7.9.2 与内嵌 JS（`qg-*.js`、`app.js`）打包进二进制。页面默认 `<head>` 还包含 Google Fonts 外链与 `preconnect`，离线部署可在 `custom-head.html` / `custom.scss` 中替换。
- **CLI**：`qg build`（`--config`/`--vault`/`--out`/`--profile`/`--json-report`）、`qg doctor`（`--config`/`--vault`/`--json-report`）、`qg serve`（`--config`/`--vault`/`--out`/`--port`/`--host`/`--no-watch`，fsnotify 监听 vault 与 `custom.scss`/`custom-head.html`）、`qg version`。`--json-report` 输出顶层 `stats`、`doctor`、`timings`；`doctor` 节除 broken/ambiguous/unpublished 列表外还有 `brokenImages` 与 `brokenHeadingAnchors`。

已实现、但早期清单曾列为未做的：

- **站内搜索**：构建期输出 `static/contentIndex.json`（每个发布页与 Canvas/Base 附加页一条，字段 `slug`/`url`/`title`/`tags`/`content`，正文按 20000 个 rune 截断）；客户端在首次打开时拉取索引，按空白分词做大小写不敏感的子串匹配，按标题 8 分、标签 4 分、正文 1 分排序，最多显示 30 条，命中片段高亮并带侧栏预览。搜索浮层支持 `Ctrl/Cmd+K`、`/` 打开（焦点不在输入控件时）、`Esc` 关闭、上下方向键选择、`Enter` 跳转、Tab 焦点循环；打开时浮层带 `role=dialog aria-modal=true`，输入框为 combobox，结果列表为 listbox/option 并维护 `aria-activedescendant`，无结果为 `role=status`。搜索关闭（`features.search: false`）时不输出索引与浮层。
- **属性面板**：笔记页标题下方用 `<details open>` 显示 frontmatter 属性（`tags` 置顶并以标签链接 pill 展示；普通数组 ≤8 项为 pill、>8 项为逗号文本，其他值为文本；保留属性如 title/date/aliases/permalink 与 `excalidraw-*`、`kanban-*` 前缀不显示；渲染为静态 HTML，由原生 `details` 折叠，不读写 `.obsidian/types.json`）。
- **Canvas**：`.canvas` 页面与 Bases 一样默认关闭，`features.canvas: true` 时生成只读页面（详见下方“可选功能”）。
- **嵌入内容里的重复 id 隔离**：每次展开 `![[note]]` 时给该片段内所有 `id` 与 `href="#..."` 同文档锚点加 `transclude-N~` 前缀；前缀避开宿主与目标源文本，嵌套嵌入每层各加一层。
- **`==高亮==` 内嵌格式**：当前高亮内容按纯文本转义输出（`**bold**` 等标记不会在高亮内再解析）。

尚未实现：

- 未链接提及（unlinked mentions）与出链列表；反向链接的 JSON 导出（只进入 `doctor` 的统计/诊断，没有逐页反链数据文件）。
- RSS/Atom、`sitemap.xml`、`robots.txt`、`canonical`、Open Graph / Twitter 元标签；`permalink` 与 `aliases` 重定向页（两者目前只从属性面板隐藏，`alias` 只用于 wikilink 解析）。
- 增量扫描与持久缓存（没有缓存目录实现，`.quartz-go-cache` 只在默认忽略列表里）；依赖失效；`--clean`、`--force`、`--minify`、`--strict`、`--concurrency`。
- dev server 的 SSE 热刷新（watch 后全量重建，浏览器手动刷新）；`serve` 不提供 `base path` 选项；watch 重建去抖固定 180ms。
- 性能基准（`go test -bench`）与黄金样本对拍测试。
- Kanban 看板、Excalidraw 渲染（`*.excalidraw.md` 被忽略模板过滤，不生成页面）、行内脚注 `^[text]`、Obsidian URI 链接样式、列表项的块 ID（列表项尾 `^id` 保留在文本中，不生成锚点）、原始 HTML 的 `sanitize` 模式。
- 搜索的 CJK bigram 倒排、构建期分片缓存与 `path:`/`tag:`/`file:`/`line:` 过滤语法（客户端只在一次会话内缓存已拉取的整份索引）。
- 模板覆盖目录、`qg init`、`.obsidian/types.json` 属性类型、标签页对子标签的聚合；图过滤语法（`path:`/`tag:`/`file:`/`-`）、孤立点开关、箭头开关与 `.obsidian/graph.json` 导入。
- `![[x.canvas]]` 画布嵌入（当前作为普通链接输出，不内嵌画布内容）。

## 安装与使用

```bash
go build -o qg ./cmd/qg

# 最简：直接指定 vault
./qg build --vault /home/yychi/Documents/learn2live --out public --profile

# 使用配置文件（默认读 ./quartz-go.yaml，也可 --config 指定）
cp quartz-go.example.yaml quartz-go.yaml
./qg build

# 检查死链 / 歧义链接 / 未发布链接 / 坏图片 / 坏标题锚点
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
  - 容器是 `role=region aria-label="画布" tabindex=0`（`aria-label` 随界面语言变化）；聚焦后在容器本身按 `+`/`=`、`-`/`_` 缩放，`0` 适配视口，方向键每次平移 40px；容器内的链接、按钮与可滚动节点保留原生按键。画布还提供缩放组、重置与全屏按钮。
  - file 节点的 `subpath`（`#Heading` / `#^block`）只嵌入对应小节：标题按当前标题归一匹配，块按段落块 ID 匹配；找不到时记录 `broken canvas subpath` 警告并回退到整篇嵌入，标题链接中的片段保留为解析出的锚点。
  - link 节点里的站内相对路径按与 Markdown 链接相同的顺序解析（精确笔记路径 → 附加页 → 附件路径 → 文件名回退），未找到的目标渲染为不可点击的 broken span；绝对 URL 保留外部链接样式，`javascript:` 等危险 scheme 被中和为 `#`；`#fragment` 同页锚点按画布实际渲染的标题（来自 text 节点和嵌入的笔记）归一，找不到标题时保留原片段并记录 broken heading reference。
- `.base`：Bases YAML 子集（table/cards/list 视图、filters、formulas、order、sort、limit）。
  - 多视图页面渲染 `role=tablist`（`aria-orientation=horizontal`），每个标签是 `role=tab`，带 `aria-controls`、`aria-selected` 与 roving `tabindex`（选中项 0，其余 -1）；面板是 `role=tabpanel` 与 `aria-labelledby`。左右方向键在标签间移动并激活（焦点跟随）。只有一个视图（或 `#View` 选中的嵌入）时不渲染 tab，只保留普通 section，没有隐藏面板。
  - 顶层 Base 页切换视图时把 `?view=<data-bases-tab>` 写入 URL（第一个视图 `0` 时删除该参数），使用 `history.replaceState` 不触发锚点滚动；刷新或 SPA 导航后从查询参数恢复选中视图。嵌入式 Base 不修改 URL。选中视图由每页作用域内的 `.bases-tab` 独立切换，同一页可有多个嵌入 Base。
  - Markdown 笔记中的 ```` ```base ```` 代码块按 Base YAML 渲染为视图（需要 `bases: true`；关闭时保持普通代码块）。
  - `![[File.base]]` 与 `![[File.base#View]]` 嵌入 Base 文件并可选视图：`#View` 大小写不敏感匹配视图名，匹配到多个时全部渲染（多于一个仍出 tab），没有匹配时回退到第一个视图；无 `#View` 时多个视图默认只显示第一个，并通过页内标签切换（由前端 JS 处理；无 JS 时仅首个视图可见）。嵌入的 Base 不写 `?view=`，链接按所在页 slug 解析。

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
- 字体变量：`$titleFont`、`$headerFont`、`$bodyFont`、`$codeFont`、`$tagFont`（标签字体，默认等于 `$codeFont`；设为其他值可让标签与正文代码使用不同字体）。
- `@include callout($type, $color, $icon, $border, $bg)`：`$color` 需为 Sass 颜色（hex/rgb）以派生半透明边框/背景；传 `$border`/`$bg` 可覆盖，传 `$icon` 可设置图标（`url(...)` 或 `var(--callout-icon-xxx)`）。自定义 callout 在 Markdown 中直接用 `> [!idea]`。
- 编译使用 LibSass（Go 内置，无 Node 依赖），支持变量、嵌套、mixin、`@import`、map、`@each` 等；不支持 Dart Sass 的 `@use`/`@forward`/`sass:map` 模块语法，自定义文件里用 `@import` 和全局函数（`map-get` 等）。`custom.scss` 里可用 `@import` 引用同目录的其他 SCSS 文件。
- 节点图颜色读取编译出的 CSS 变量，会自动跟随；Mermaid 使用内置 default/dark 主题，代码高亮使用 chroma 的 github/github-dark，需要时在 `custom.scss` 中覆盖对应类。
- 基础样式在 `html` 上设置 `scrollbar-gutter: stable`，避免滚动条出现/消失造成横向跳动；右侧栏在阅读模式下通过 `inert` 移出焦点顺序并以透明度隐藏，指针进入或按 Tab 时由 `qg-theme.js` 加上 `qg-reveal` 临时显现并解除 `inert`（搜索浮层打开时同样会临时揭示其所在侧栏）。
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
- 静态托管：GitHub Pages 等支持无扩展名映射；Nginx 需配置 `try_files $uri $uri.html $uri/ =404;`。当前 `baseUrl` 只用于生成 404 页面的 `<base href>`（取其路径部分，未设置或只有主机名时为 `/`），不生成 sitemap/canonical/RSS。深层路径的 404 用这个 `<base>` 解析 CSS/JS，所以子路径部署（如 `https://example.com/quartz/`）时请把 `baseUrl` 设为包含该子路径，否则深层 404 的资源会 404。`./qg serve` 本地以站点根路径提供页面，自动把 404 的 base 改写为 `/`。

## 诊断报告

`qg doctor` 在临时目录里完整构建一次（不触碰已有输出），run 后按类别打印问题：

- `broken links`（最多 100 条）、`ambiguous links`（50）、`links to unpublished pages`（50）、`broken images`（100）、`broken heading anchors`（50）与 `warnings`（50）；超出部分打印 `… and N more`。
- 坏图片来自解析期记录：图片目标不存在（`asset not found`）、目标其实是 Markdown 笔记（渲染为链接并给出 `targets a markdown note (rendered as a link)`）、路径越出 vault、Markdown 笔记不存在、图片本身又是链接文本（保留原 `<img>`）；同一问题在画布重复渲染时按 `(source, target, reason)` 去重。
- 坏标题锚点记录 `heading not found`，包含 Markdown 链接与画布 link 节点产生的未命中锚点。
- `--json-report PATH`（`build` 与 `doctor` 均支持）写出的 JSON 固定有三个顶层键：`stats`（构建统计，含 `warnings` 数组）、`doctor`（与 doctor 命令相同的 `DoctorReport`，含 `brokenLinks`/`ambiguousLinks`/`unpublishedLinks`/`brokenImages`/`brokenHeadingAnchors`）与 `timings`（`totalMs` 等毫秒数）。退出码为 0 表示构建完成，问题通过报告体现，不会让 doctor 以非零退出。

## 包结构

```
cmd/qg/                  CLI（build / doctor / serve / version）
internal/config/         配置加载、发布过滤（glob + frontmatter 规则）
internal/vault/          vault 扫描、忽略规则、.obsidian/app.json
internal/frontmatter/    YAML frontmatter 拆分
internal/ofm/            goldmark + Obsidian 扩展（wikilink/embed/callout/highlight/math/tag/blockid/comment）
internal/site/           链接解析、反链、标签/目录树、页面渲染与输出、doctor 审计、Canvas 与 Bases 渲染
internal/slug/           Quartz 风格 slug/相对链接/anchor 生成
internal/glob/           glob 匹配（支持 **）
internal/assets/         内嵌模板、SCSS 与静态资源（qg-*.js / app.js / KaTeX / Mermaid / d3）
docs/                    需求与技术栈文档
```

## 开发

```bash
go test ./...
go vet ./...
```

测试覆盖：slug/链接规则、OFM 语法（callout、注释、高亮、数学、heading id、块 ID、标签、脚注、表格内 wikilink）、frontmatter、发布过滤、以及一个覆盖链接解析/嵌入/反链/标签页/目录页/草稿过滤的端到端 fixture。
