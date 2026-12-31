# quartz-go 需求规格说明书

> 版本：v1.0（决策已确认）｜日期：2026-12-26
> 目标 vault：`/home/yychi/Documents/learn2live`
> 参考实现：Quartz v4（主要参考）；Quartz v5 仅作功能参考，明确不追随其插件化拆分架构
>
> **实现进度说明（2026-12-30 按代码核对）**：本文件是需求与决策记录，需求条目、优先级与已确认决策保持原样；各需求的落地状态集中见文末「12. 当前实现状态对照」。里程碑表已补「状态」列。

---

## 1. 背景与目标

### 1.1 背景

Quartz v4 把 Obsidian vault 转成静态站的体验很好，但在当前 vault 上一次构建需要几十秒到分钟级。Quartz v5 转向「核心 + 社区插件生态」后，配置、布局、插件版本被拆得很散（`quartz.config.yaml` + `quartz.lock.json` + `.quartz/plugins/` + `extends` + `quartz.ts` 兜底），对个人站是负收益。

本项目目标：重新实现一款**高性能、单二进制、全部兼容 Obsidian 语法与文件格式**的静态站点生成器。核心功能向 Quartz v4 看齐并补齐：

- 双向链接 / 反向链接 / 出链
- 全局节点图（可交互）
- 站内搜索、目录、标签页
- 增量构建 + 本地实时预览

### 1.2 目标 vault 实测画像（2026-12-26）

| 指标 | 数值 |
|---|---|
| 文件总数 | 2629（含大量 vault 内嵌工程文件：py/pyc/png 等） |
| Markdown 笔记 | 469 篇，合计约 2.6 MB |
| 附件（`assets/`） | 约 41 MB（png/jpg/svg/gif，另有 pptx/pdf） |
| `.canvas` 文件 | 4 |
| `.base` 文件 | 1 |
| Excalidraw 笔记 | 8 |
| Kanban 笔记 | 1 |
| 含 wikilink 的笔记 | 372 |
| 含 embed（`![[...]]`）的笔记 | 30（以图片为主，含少量 note 嵌入） |
| 含 callout 的笔记 | 51 |
| 含数学公式（启发式估计） | 27 |
| 含 mermaid 的笔记 | 8 |
| 含普通 Markdown 链接的笔记 | 38 |
| 同名 basename 冲突 | 1 组（`日报.md`） |
| 主要社区插件 | dataview、excalidraw、kanban、templater、callout-manager、number-headings、obsidian-git 等 |
| Obsidian 关键设置 | `useMarkdownLinks: false`（wikilink）、`strictLineBreaks: true`、`attachmentFolderPath: assets`、`newLinkFormat: relative` |

> 说明：`strictLineBreaks: true` 表示单换行按 CommonMark 折叠为空格（不是 `<br>`）；`false` 时单换行渲染为换行。生成器必须读取这一设置。

### 1.3 成功标准

1. 对目标 vault 的冷构建在 16 核机器上 ≤ 2 秒（不含首次附件拷贝），增量单篇编辑 ≤ 300 ms。
2. Obsidian 核心 Markdown 语法与链接语义全部正确渲染；验收用黄金样本与 Obsidian 自身解析结果（metadataCache）对比。
3. 产出可直接部署到任意静态托管（GitHub Pages / Netlify / 自建 Nginx）的站点，无 Node/服务端运行时依赖。
4. 单二进制分发；Linux/macOS/Windows 可交叉编译。

---

## 2. 非目标（Out of Scope）

- 不做编辑器、不做 Obsidian 的替代品；只消费 vault，不修改 vault。
- 不执行 vault 中的 JavaScript（Templater、QuickAdd、Dataview JS 等写作期逻辑），不内嵌浏览器/JS 运行时去运行 Obsidian 插件。
- 不做动态后端、评论系统、账户体系、在线同步。
- v1 不提供 JS/WASM 插件运行时（提供 Go 侧扩展点与模板覆盖即可）。
- 不追求逐像素复刻 Obsidian 桌面端主题；主题兼容见待确认项 D3。

---

## 3. 术语

| 术语 | 含义 |
|---|---|
| Note | vault 中的 `.md` 文件 |
| Attachment | 非 Markdown 资源（图片、音视频、PDF、office 文档等） |
| Wikilink | `[[note]]` 形式链接，含别名/标题/块引用变体 |
| Embed / Transclusion | `![[note]]`、`![[note#heading]]`、`![[note#^block]]`、`![[image.png\|300]]` 等嵌入 |
| Backlink | 目标页面的反向链接（谁链接了我） |
| Outgoing link | 当前页面的出链 |
| Graph | 以页面为节点、链接为边的全局有向图 |
| MOC | Map of Content，索引/导航类笔记 |
| MPA | 多页面应用，每页独立 HTML（本项目默认形态） |

---

## 4. 功能需求

> 优先级：**P0** = v1.0 必须；**P1** = v1.x 紧随其后；**P2** = 后续按需。

### 4.1 Vault 扫描与输入（IN）

| 编号 | 需求 | 优先级 |
|---|---|---|
| IN-01 | 递归扫描 vault，识别 `.md`、`.canvas`、`.base`、常见附件类型；其余文件默认忽略（可在配置中加回）。 | P0 |
| IN-02 | 默认忽略：`.git`、`.obsidian`、`.trash`、`.node_modules`、`.DS_Store`；支持用户 glob（如 `**/*.pyc`、`__obex/**`、`work/**/node_modules/**`）。 | P0 |
| IN-03 | 读取 `.obsidian/app.json` 中影响渲染的字段：`useMarkdownLinks`、`strictLineBreaks`、`attachmentFolderPath`、`newLinkFormat`；缺失时取 Obsidian 默认值；显式配置覆盖之。 | P0 |
| IN-04 | 路径归一化：UTF-8（允许中文、空格、emoji、特殊符号）；匹配时按 Unicode 归一化 + 大小写不敏感（Obsidian 语义），显示保留原始大小写。 | P0 |
| IN-05 | 拒绝越界路径；符号链接处理策略可配（默认不跟随，防循环）。 | P0 |
| IN-06 | 增量扫描：目录变化检测 + 每文件 `size+mtime` 快速判断，内容变化以 xxhash 兜底（mtime 不可靠时）。 | P1 |
| IN-07 | 附件拷贝策略：`referenced`（仅被发布页引用的附件，默认）或 `all`。 | P0 |
| IN-08 | 大文件上限、二进制安全读取、MIME 映射。 | P0 |

### 4.2 配置（CFG）

| 编号 | 需求 | 优先级 |
|---|---|---|
| CFG-01 | 单配置文件 `quartz-go.yaml`（路径可 `--config` 指定，默认在仓库根/工作目录）。字段分组：`site`（title/description/baseUrl/lang/author）、`vault`、`out`、`ignore`、`publish`、`url`（slug 策略）、`markdown`（strictLineBreaks: auto\|true\|false、rawHtml）、`features`（search/graph/math/mermaid）、`theme`（css/代码高亮主题/字体）、`dev`（port）、`cache`。 | P0 |
| CFG-02 | CLI 参数覆盖配置文件；不对 `--vault`/`--out` 时即使无配置文件也能按默认值构建。 | P0 |
| CFG-03 | 配置校验：字段名拼错、类型错误、未知字段给出带行号的可读报错。 | P1 |
| CFG-04 | 配置变更纳入缓存失效 key。 | P0 |

### 4.3 Obsidian Markdown 语法（MD）

> 原则：以 Obsidian 实际渲染为准，而非「标准 Markdown」。所有条目都需要黄金样本测试。

| 编号 | 语法 | 行为要求 | 优先级 |
|---|---|---|---|
| MD-01 | YAML frontmatter | 解析 `---` 块；支持 aliases、tags、cssclasses、publish、draft、permalink、date、description 及自定义属性；属性中形如 `"[[X]]"` 的值识别为链接（进入反链/图，P1 校准）；非法 YAML 降级为无 frontmatter 并告警，不中断构建。 | P0 |
| MD-02 | 段落与换行 | 遵循 CommonMark 加 `strictLineBreaks` 设置；行尾两空格/反斜杠为硬换行。 | P0 |
| MD-03 | 标题 | ATX 1–6 级；生成稳定锚点 id（Obsidian/GitHub 风格需校准，见 D2 备注）；支持重复标题去重编号。 | P0 |
| MD-04 | 强调/删除线/行内代码/转义/HTML 实体 | CommonMark + GFM 行为。 | P0 |
| MD-05 | 高亮 | `==text==`，代码块内不生效，支持转义。 | P0 |
| MD-06 | 注释 | `%%行内%%` 与 `%%\n块\n%%` 不渲染；不破坏前后文；未闭合时按普通文本处理。 | P0 |
| MD-07 | 列表/任务列表 | 有序/无序、嵌套、loose/tight；`[ ]`、`[x]`、`[X]`；自定义状态 `[?]`、`[>]`、`[!]` 等保留为 `data-task` 属性；可点击勾选状态仅静态展示（P1）。 | P0 |
| MD-08 | 表格 | GFM 对齐；单元格内支持 wikilink（`\|` 转义）、行内代码、数学；表格内 wikilink 的解析必须正确。 | P0 |
| MD-09 | 引用块 | 支持嵌套；callout 由引用块识别（见 MD-10）。 | P0 |
| MD-10 | Callout | `> [!type]`、`> [!type]+`/`-`（折叠）、自定义标题、嵌套 callout；内置类型全部映射（note/summary/abstract/tldr/info/todo/tip/hint/important/success/check/done/question/help/faq/warning/caution/attention/failure/fail/missing/danger/error/bug/example/quote/cite）；输出 `data-callout` 等语义属性，便于 CSS 主题。 | P0 |
| MD-11 | 代码块 | fenced/indented、语言别名；构建期语法高亮（确定性、可缓存）；未知语言降级 plaintext；行号可选。 | P0 |
| MD-12 | 普通链接与图片 | `[text](url)`、`![](img)`；外链与内链区分；内部 `.md` 链接重写（见 4.4）。 | P0 |
| MD-13 | 脚注 | `[^id]` 引用+定义、行内脚注 `^[text]`；编号、回跳链接、重复标签处理；脚注在 transclusion 中 id 唯一化（P1）。 | P0 |
| MD-14 | 数学公式 | `$inline$`、`$$block$$`、多行公式；代码块/行内代码内不解析；`\$` 转义；美元货币启发式与 Obsidian 对齐。渲染器：KaTeX，本地自托管、按需加载（D4）。 | P0 |
| MD-15 | Mermaid | ` ```mermaid ` 代码块交给客户端懒加载渲染；渲染失败回退源码显示。 | P0 |
| MD-16 | 原始 HTML | 与 Obsidian 一致透传（`<video>`、`<div>` 等）；提供 `rawHtml: allow\|sanitize\|escape` 配置。 | P0 |
| MD-17 | Obsidian URI | `obsidian://...` 链接不跳转，标记样式并显示提示。 | P0 |
| MD-18 | 块 ID | 段尾/列表项尾 `^id`：输出中移除标记、生成锚点 `id="^id"`；可作为链接与嵌入目标。 | P0 |
| MD-19 | Dataview 行内字段 | `[key:: value]` 解析进元数据并作为文本展示（供 Dataview 子集/搜索使用）。 | P1 |
| MD-20 | 其他 OFM | 阻断符、标签 `#tag`（含嵌套 `#a/b`，纯数字不算标签，代码块内不解析；frontmatter tags 合并）；未闭合/畸形语法不 panic。 | P0 |

### 4.4 链接解析与 URL（LINK）

| 编号 | 需求 | 优先级 |
|---|---|---|
| LINK-01 | 支持全部 wikilink 变体：`[[Page]]`、`[[Page\|alias]]`、`[[Page#Heading]]`、`[[#Heading]]`（同页）、`[[Page#^blockid]]`、`[[#^blockid]]`、`[[Page#Heading\|alias]]`、表格内 `\|` 转义；`.md` 后缀可选；可带路径 `[[folder/Page]]`。 | P0 |
| LINK-02 | 解析顺序（逐条固化并测试）：① 若目标含 `/` 或命中库内路径，按路径精确匹配（大小写不敏感，自动补 `.md`）；② 否则按文件名匹配，先当前笔记所在目录，再全库唯一匹配；③ 仍歧义时按确定性规则（同目录优先 → 最短路径 → 字典序）选取并在报告中列出歧义；④ frontmatter alias 匹配（P1）；⑤ 附件按文件名/路径匹配。解析结果必须可报告（对每个输入链接输出 resolved/broken/ambiguous）。 | P0 |
| LINK-03 | URL 生成（对标 Quartz v4）：slug 保留大小写与中文；空格→`-`、`&`→`-and-`、`%`→`-percent`、去掉 `?`/`#`；`index.md` 对应目录路径；页面输出 `slug.html`、内部链接相对且省略 `.html`；中文路径 href 百分号编码；标题锚点用 github-slugger 风格；块引用锚点 `#^id`；`permalink`（P1）与 `aliases` 重定向页（P1）。 | P0 |
| LINK-04 | 死链：渲染为带 `broken` 类的纯文本（不可点击），收集到构建报告；支持严格模式直接失败。 | P0 |
| LINK-05 | 嵌入/转写：note 全文嵌入、`#Heading` 片段嵌入、`#^blockid` 块嵌入；图片/音视频/pdf 嵌入；canvas/base 嵌入；递归深度上限（默认 5）+ 环检测（输出占位提示）；嵌入内容中的链接按原文档上下文解析；嵌入计入反链与图边。 | P0 |
| LINK-06 | 嵌入尺寸与别名：`![[img.png\|300]]`、`![[img.png\|300x200]]`、`![[img.png\|alt]]`（P1）；`![[audio.mp3]]`、`![[video.mp4]]`。 | P0 |
| LINK-07 | 链接文本中所有特殊字符转义安全；标题锚点符段化规则与 Obsidian 对齐（需黄金样本校准）。 | P0 |
| LINK-08 | 链接指向被排除（draft/未发布）页面时的表现：不输出可点击 href，带 `unpublished` 样式/提示，计入报告（行为见 D5）。 | P0 |
| LINK-09 | 可选校验模式：输出 `resolved.json`（每个源文件的链接解析结果），供与 Obsidian 对比与 CI 检查。 | P1 |

### 4.5 反向链接与出链（BL）

| 编号 | 需求 | 优先级 |
|---|---|---|
| BL-01 | 构建期建立引用索引：对每个页面记录 `(source, target, kind[body/frontmatter/embed], anchor, snippet, line)`；同一文件多次引用合并计数保留上下文。 | P0 |
| BL-02 | 笔记页渲染「反向链接」区块：按来源文件分组，显示上下文片段（目标两侧各约 50 字符、高亮匹配），可点击跳转；无反链时隐藏或显示空态。 | P0 |
| BL-03 | 「未链接提及」（unlinked mentions）：其他已发布页面中出现该页标题/别名但未加链接的文本，可一键开关（P1）。 | P1 |
| BL-04 | 「出链」列表：当前页所有出链（含嵌入），标注外部链接/内部链接（P1）。 | P1 |
| BL-05 | 嵌入 `![[...]]` 与 frontmatter 中的链接计入反链；自引用单独处理（默认不计入面板，仍计入图边权重需确认）。 | P0 |
| BL-06 | 反链数据可直接通过 `--json` 或独立文件导出，便于外部分析与测试断言。 | P1 |

### 4.6 全局图（GRAPH）

| 编号 | 需求 | 优先级 |
|---|---|---|
| GR-01 | 图数据：节点 = 已发布笔记（可选包含附件、标签节点）；边 = 有向链接（wikilink、Markdown 内链、嵌入）；按 `(source,target)` 去重并累计 weight；输出紧凑 JSON（数组编码）。 | P0 |
| GR-02 | 可交互图页面：平移/缩放、悬停高亮邻接、点击打开笔记、节点标签、拖拽固定、重置视图、适应窗口。 | P0 |
| GR-03 | 过滤与着色：按搜索词/标签/路径（Obsidian 图过滤语法子集：`path:`、`tag:`、`file:`、`-` 排除、引号短语）；孤立点开关；颜色分组（按标签/路径 glob）；箭头开关；节点大小按度数；缩小时隐藏标签。导入 `.obsidian/graph.json` 的 filters/groups/forces 为 P1。 | P0（导入 P1） |
| GR-04 | 局部图（local graph）：每页右侧栏常驻，显示当前页 1 跳邻域（可后续支持 1–5 跳）；实时力模拟（d3-force：斥力/弹簧/碰撞/中心引力），拖拽钉住并可回弹、缩放、平移、hover 高亮、点击跳转；Canvas 2D 渲染。 | P0 |
| GR-05 | 渲染性能：目标 vault（469 节点）首屏 ≤ 500 ms；5k 节点/20k 边初始化 ≤ 2 s 且平移缩放流畅；构建期给出确定性初始布局，客户端用 d3-force 实时模拟（拖拽/回弹动效，静止后停止计时器）；支持降级（放大才显示文字、超过阈值隐藏边箭头）。 | P0 |
| GR-06 | 图数据体积预算：469 节点 + 全部边 gzip 前 ≤ 150 KB（实测后调整）。 | P0 |
| GR-07 | 确定性：同输入同布局（构建期布局种子固定），不依赖客户端随机数。 | P0 |
| GR-08 | 标签节点、附件节点（P2，视需求）。 | P2 |

### 4.7 站内搜索（SEARCH）

| 编号 | 需求 | 优先级 |
|---|---|---|
| SR-01 | 构建期生成索引：标题、标题层级、正文、标签、别名、路径、日期；按页分片（可按大小合并）并生成 manifest。 | P0 |
| SR-02 | 中文支持：CJK 按 bigram 建索引 + ASCII 按词（小写折叠、前缀匹配）；不依赖外部分词器；保证「中文短语」「混合中英」搜索命中。 | P0 |
| SR-03 | 搜索弹窗：快捷键（Ctrl/Cmd+K）、即时结果（≤ 50 ms）、片段高亮、键盘上下选择、回车跳转。 | P0 |
| SR-04 | 过滤语法子集：`path:`、`tag:`、`file:`、`line:`、引号短语、大小写开关；排序按字段权重（标题 > 标题层级 > 正文）或简化 BM25。 | P1 |
| SR-05 | 索引按内容分片缓存，未变页面不重建；索引体积预算（目标 vault ≤ 1.5 MB 未压缩，可 br/gzip）。 | P0 |
| SR-06 | 中文搜索质量回归用例（如「算法题」「双向链接」「缓存一致性」）。 | P0 |

### 4.8 页面与站点输出（SITE）

| 编号 | 需求 | 优先级 |
|---|---|---|
| SITE-01 | 路由（对标 Quartz v4）：笔记页、文件夹索引页（目录内 `index.md` 映射为目录页）、标签页、404、附件、别名重定向页（P1）；输出文件为 `slug.html`（`index.md` → `dir/index.html`）；标签页列出该标签下所有页面（含子标签聚合，P1）。 | P0 |
| SITE-02 | 页面布局：站点标题栏（标题/搜索/暗色切换）、左侧文件树（可折叠、排序）、正文、右侧目录（TOC）、反向链接区、页脚；响应式移动端；布局用 Go 模板 + CSS 变量，可覆盖。 | P0 |
| SITE-03 | 暗/亮主题切换，记忆偏好，默认跟随系统；`prefers-color-scheme` 无 JS 也可用。 | P0 |
| SITE-04 | 标题锚点 + 右侧 TOC + 滚动高亮（scrollspy）。 | P0 |
| SITE-05 | 附件只拷贝被引用项；文件名可哈希；`<img loading="lazy">`；SVG 安全处理。 | P0 |
| SITE-06 | SEO/分发：`<title>`/description/canonical/OG、RSS/Atom、`sitemap.xml`、`robots.txt`、favicon、404 页。 | P1 |
| SITE-07 | 输出确定性：排序固定、无构建时间戳、同输入字节级一致（便于缓存与 diff）。 | P0 |
| SITE-08 | 代码高亮主题随明暗切换；高亮在构建期完成（页面无 JS 也可读）。 | P0 |
| SITE-09 | 可选 HTML/CSS/JS 压缩（默认构建生产开启，调试关闭）。 | P1 |
| SITE-10 | 无前端框架依赖；JS 按需加载（mermaid、KaTeX 仅在含对应内容的页面/需要时加载）。 | P0 |
| SITE-11 | SPA 导航（对标 Quartz `enableSPA: true`，默认开启）：拦截内部链接，fetch 新页面并局部替换内容区、更新历史与滚动位置，无 JS 时退化为普通多页导航；可配置关闭。 | P0 |
| SITE-12 | 链接悬停预览（对标 Quartz 的 popover，默认开启）：悬停内容区内部链接 150ms 后在锚点附近弹出预览卡片（取目标页 `article.popover-hint` 内容，含标题与正文片段），支持翻转/防溢出视口、斜杠锚点定位、客户端缓存、SPA 导航时清理；`data-no-popover` 可禁用。 | P0 |

### 4.9 Obsidian 文件格式支持（FMT）

| 编号 | 需求 | 优先级 |
|---|---|---|
| FMT-01 | 附件渲染：图片 png/jpg/jpeg/gif/webp/svg/avif；音频 mp3/wav/ogg/m4a；视频 mp4/webm/mov；PDF（`<iframe>` 或链接）；其他类型给下载链接。 | P0 |
| FMT-02 | `.canvas`（JSON Canvas 1.0）：文本节点（按 Markdown 渲染）、文件节点（引用笔记/图片，可跳转）、链接节点、分组节点；边（起止边、标签、颜色、箭头）；画布页面支持平移缩放；`![[x.canvas]]` 嵌入。 | P1 |
| FMT-03 | `.base`（Obsidian Bases）：解析 YAML；实现安全子集（table/cards/list 视图、filters 的 and/or/not/比较/contains、sort、order、formulas 子集、summaries）；动态/完整函数集不做。 | P2 |
| FMT-04 | Excalidraw：`*.excalidraw.md`（`## Drawing` 下的 `compressed-json` 使用 LZString 解压）与独立 `.excalidraw`；构建期生成静态 SVG（常用图元子集）或客户端懒加载官方渲染器；先只做静态回退。 | P2 |
| FMT-05 | Kanban：识别 `kanban-plugin: board`，解析 `## 列名` 分列与卡片（卡片内 Markdown、任务、日期元数据），只读渲染看板；嵌入支持。 | P1 |
| FMT-06 | `.obsidian/types.json`：按属性类型渲染属性区（text/list/number/checkbox/date/datetime/tags/aliases）；可在页面上折叠显示属性区（与 Obsidian「Properties in document: visible」对应）。 | P1 |
| FMT-07 | 发布页上的属性区/元数据展示：默认折叠，`frontmatter` 中 `cssclasses` 映射到页面容器 class。 | P1 |

### 4.10 发布控制（PUB）

| 编号 | 需求 | 优先级 |
|---|---|---|
| PUB-01 | 过滤规则：配置 include/exclude glob + 按 frontmatter 字段的规则（字段名 + 期望值 + 动作），默认全发布，规则由配置开启；`draft: true`、`publish: false`、`dg-publish: true` 均可作为示例规则。 | P0 |
| PUB-02 | 被排除页面的链接处理：按 LINK-08 输出「未发布」状态；不生成其页面和附件（除非被其他页面引用）。 | P0 |
| PUB-03 | 标签页是否暴露可配置（隐藏标签：配置或 frontmatter）。 | P1 |
| PUB-04 | 构建报告：`report.json`（broken links、ambiguous links、unpublished links、解析统计、耗时），`doctor` 命令读取人类可读版本。 | P0 |

### 4.11 构建、增量与缓存（BUILD）

| 编号 | 需求 | 优先级 |
|---|---|---|
| BUILD-01 | 管线阶段清晰：scan → frontmatter → parse → link resolve → graph/backlinks → render → emit → report；阶段可 profile。 | P0 |
| BUILD-02 | 并行：解析与渲染使用 worker pool（默认 `GOMAXPROCS`，可 `--concurrency` 限制）；输出顺序确定。 | P0 |
| BUILD-03 | 持久缓存目录（默认 `.quartz-go-cache/`，可配/可禁用）：key = 相对路径 + size + xxhash + 配置哈希 + 解析器版本；缓存解析结果、链接、渲染产物。 | P0 |
| BUILD-04 | 依赖驱动失效：文件 A 变更 → 重渲染 A、转写 A 的页面、以 A 为目标的页面（反链区）、A 的旧/新标签页、目录列表页、搜索分片、图数据；新增/删除/重命名影响同名歧义解析的候选页面。 | P0 |
| BUILD-05 | 原子输出与删除清理：被删页面的旧产物移除；可选先写临时目录再切换。 | P0 |
| BUILD-06 | watch + serve：保存后去抖（50–100 ms）重建；HTTP 服务 + SSE 热刷新；可配端口/base path；404 回退到 404 页。 | P0 |
| BUILD-07 | 无变更重建：检测 manifest 相同即跳过，目标 ≤ 150 ms。 | P0 |
| BUILD-08 | `--clean`、`--force`、缓存版本升级自动迁移。 | P1 |
| BUILD-09 | `--profile` 输出各阶段耗时与最慢文件 Top N。 | P0 |

### 4.12 命令行（CLI）

| 命令 / 参数 | 说明 | 优先级 |
|---|---|---|
| `qg build` | 构建；`--vault`、`--out`、`--config`、`--clean`、`--force`、`--minify`、`--concurrency N`、`--profile`、`--json-report PATH` | P0 |
| `qg serve` | 构建 + 本地服务 + watch 热更新；`--port`、`--host` | P0 |
| `qg doctor` | 链接/歧义/未发布/附件引用检查，输出人类可读与 JSON 两种 | P0 |
| `qg version` | 版本号 | P0 |
| `qg init` | 生成默认配置文件（可选） | P2 |

- 退出码：0 成功（含 warning）；1 配置/IO 错误；2 严格模式下存在内容错误。
- stdout 打印统计摘要（文件数、耗时、broken 数等），警告走 stderr。

### 4.13 扩展点（EXT）

| 编号 | 需求 | 优先级 |
|---|---|---|
| EXT-01 | 模板覆盖目录（用户自定义 layout 片段/CSS/JS 覆盖内置）。 | P1 |
| EXT-02 | Go 侧扩展接口（自定义解析器/组件在编译期注册）；v1 不做运行期插件加载。 | P2 |

---

## 5. 非功能需求（NFR）

### 5.1 性能预算（目标 vault，16 核，SSD）

| 指标 | 目标 |
|---|---|
| 冷构建（不含首次附件拷贝） | ≤ 2.0 s（单核回退 ≤ 5 s） |
| 冷构建（含 41 MB 附件拷贝） | ≤ 5 s |
| 增量：单篇编辑 → 页面可访问 | ≤ 300 ms |
| 增量：无变更重建 | ≤ 150 ms |
| 峰值内存 | ≤ 512 MB（10k 篇合成压测 ≤ 2 GB） |
| 全局图数据生成 | ≤ 200 ms |
| 全局图首屏（469 节点） | ≤ 500 ms |
| 搜索输入 → 结果 | ≤ 50 ms |
| 二进制体积（含前端资源） | ≤ 50 MB |

> 以上为提议值，待 D8 确认。验收时以同一机器上 Quartz v4 的实测基线作对照。

### 5.2 可靠性

- 任意单文件解析失败不导致整体失败：记录告警并降级输出；`--strict` 下失败。
- YAML 解析安全（不执行任意对象构造）；转写环、深嵌套、超大表格/公式都能被限制。
- 输出目录内路径安全检查；不写到 `out` 之外。

### 5.3 安全

- 不执行 vault 里的脚本模板；Templater/QuickAdd 模板当普通文本处理并告警（如 `tp.`、`<%`）。
- 搜索关键词等用户输入回显必须转义（防自 XSS）。
- 附件 SVG 原样输出（与 Obsidian 一致）并在文档中提示作者自行保证内容可信。

### 5.4 可移植与可维护

- 单二进制；Linux/macOS/Windows（amd64/arm64）构建；无 Node 运行时依赖。
- 测试：单元测试 + 黄金样本 + 端到端 + 性能基准；覆盖率门槛待定。
- 文档：配置项、CLI、兼容性说明、迁移指南（从 Quartz 4 配置迁移友好）。

### 5.5 可访问性与国际化

- 语义化标签、可键盘操作、焦点可见、对比度达 AA（P1）。
- 界面文案 zh-CN / en 双语；日期本地化；中文断行；默认系统字体，不请求外网资源（离线友好）。

---

## 6. 验收标准（AC）

| 编号 | 验收项 |
|---|---|
| AC-01 | 对目标 vault 执行 `qg build --vault /home/yychi/Documents/learn2live --out /tmp/site` 成功（exit 0）；无 panic；输出 `report.json` 含 broken/ambiguous/statistics。 |
| AC-02 | 黄金样本（从目标 vault 抽取 ~50 篇，覆盖全部 MD 语法与链接变体）与 Obsidian 的渲染/解析结果逐项核对：链接目标、显示别名、heading anchor、embed 展开、反链集合一致。可通过一个导出 Obsidian `metadataCache.resolvedLinks` 的小插件产出 ground truth JSON 做对比。 |
| AC-03 | 反链断言：抽取若干页面，断言反链来源集合与上下文片段。 |
| AC-04 | 图数据：节点集合 = 发布页面；边集合/权重正确；布局确定（两次构建产物一致）。 |
| AC-05 | 性能：`--profile` 数据满足 5.1 表中 P0 指标；附 10k 合成 vault 压测报告。 |
| AC-06 | 无 Node 依赖的二进制完成构建与预览；断网环境页面（不含 CDN 请求）可用。 |
| AC-07 | 重复构建确定性：两次构建产物逐字节一致（哈希清单一致）。 |

---

## 7. 里程碑（草案）

| 里程碑 | 内容 | 当前状态（按代码核对） |
|---|---|---|
| M0 | 需求冻结 + 技术选型确认（本轮） | 完成（本文档与 TECH-STACK 的决策记录） |
| M1 | 项目骨架；P0 Markdown/OFM 解析；链接解析；静态输出；基础页面模板；CLI `build`；黄金样本回归 | 已完成骨架、OFM 解析、链接解析、静态输出、基础模板与 `build`；黄金样本对比未见测试实现（有单测与端到端 fixture） |
| M2 | 反链/出链；全局图；搜索；布局与主题完善；标签页/目录页 | 反链、全局/局部图、站内搜索、标签页/目录页、SPA、悬停预览已完成；「出链」列表未实现 |
| M3 | 增量构建 + watch/serve；性能达标与实测报告；`doctor`；发布过滤完整化 | watch/serve（全量重建，无 SSE）、`doctor`（含坏图/坏标题锚点）、发布过滤、`--profile` 已完成；增量缓存、依赖失效、`--concurrency`、基准测试与实测报告未实现 |
| M4 | Canvas / Kanban / 属性区 / SEO（RSS、sitemap）；P1 项 | Canvas（含 link/file/group、subpath、键盘可达）、属性区、嵌入 id 隔离、高亮已完成；Kanban、行内脚注、Obsidian URI、SEO（RSS/sitemap/canonical/OG）、permalink/别名重定向页未实现 |
| M5 | Bases 子集、Excalidraw、模板覆盖等 P2（按需） | Bases 子集已完成（table/cards/list、filters、formulas、sort、limit、多视图 tab + `?view=N`、`![[File.base#View]]`）；Excalidraw、模板覆盖未实现 |

---

## 8. 风险与对策

| 风险 | 对策 |
|---|---|
| 链接解析规则与 Obsidian 存在细微差异（同名文件、相对路径、大小写） | 用 Obsidian 导出的 resolvedLinks/backlinks 作 ground truth，建回归用例 |
| OFM 与 CommonMark 冲突（表格内 wikilink、`$` 数学、注释与代码块） | 自研 inline/block 扩展 + 黄金样本 + 模糊测试 |
| 插件语法范围膨胀（Dataview/Bases/Excalidraw） | 按 4.9 分级，P2 范围先定子集；不追求运行插件 JS |
| 增量缓存正确性 bug（漏失效） | 依赖图单测 + 随机变更的「增量结果 == 全量结果」对拍测试 |
| 中文搜索质量 | bigram + 查询扩展，固定中文查询回归集 |
| 性能目标在低配机/超大 vault 不达标 | 可配置并发、缓存、按需加载；提供基准与降级策略 |

---

## 9. 已确认决策（2026-12-26 用户拍板）

| 编号 | 决策 |
|---|---|
| D1 | 兼容范围按建议：核心语法 P0；Canvas/Kanban P1；Bases 子集与 Excalidraw P2；Templater/Dataview 不执行（查询块原样展示/可隐藏）。 |
| D2 | URL 对标 Quartz v4：slug 保留大小写与中文；规则 `空格→-`、`&→-and-`、`%→-percent`、去掉 `?`/`#`；`index.md` 对应目录路径；页面输出 `slug.html`；内部链接用相对路径并省略 `.html`；需服务器 `try_files $uri $uri.html $uri/ =404` 等价配置（或托管平台自带支持）。 |
| D3 | 自带一套主题 + CSS 变量（class 命名为未来兼容 Obsidian 主题留余地）。 |
| D4 | 数学渲染用 **KaTeX**（本地自托管、按需加载）。 |
| D5 | 发布过滤：配置驱动 + 支持按 frontmatter 指定字段过滤（字段名、期望值、动作）；默认全发布，规则由配置开启。 |
| D6 | 需要支持 subpath 部署：`baseUrl` 可带路径前缀；内部资源与站内链接相对化；dev server 支持 base path。 |
| D7 | 页面形态对标 Quartz：默认开启 SPA 导航（无 JS 退化为普通多页）。 |
| D8 | 性能目标按 5.1 节接受，实测后校准。 |
| D9 | 项目名沿用 `quartz-go`。 |
| D10 | `__obex`、内嵌 python 工程等通过配置排除；默认忽略 `.obsidian`、`.trash`、`.git`。 |

---

## 10. 备注：已确认的本地环境（2026-12-26）

- Go 1.27.3、Rust 1.99.1 / cargo、g++ 16.2.1 / clang 23、CMake 4.4.5、Node 26.13.0
- 16 核 CPU，27 GB 内存
- 工作目录 `/home/yychi/Documents/deepseek-harness/quartz-go` 已包含本 `docs/` 与 M1 实现（进度见根目录 README.md）

## 11. 配置片段（D5 发布过滤）

```yaml
publish:
  default: include          # include | exclude
  include: []               # 可选路径 glob 白名单
  exclude: ["__obex/**"]    # 路径 glob，命中即不发布
  rules:                    # 按顺序匹配，第一条命中生效
    - field: draft
      equals: true
      action: exclude
    - field: publish
      equals: false
      action: exclude
    - field: dg-publish
      equals: true
      action: include
```


---

## 12. 当前实现状态对照（2026-12-30 按代码核对）

> 需求编号沿用上文；「已实现」指代码里有对应行为，「缺失/差异」列出仍未做或与需求原文不同的部分。未在表中列出的条目保持原文，作为后续需求。

### 12.1 已实现（与需求一致或超出）

| 需求 | 实现要点 |
|---|---|
| IN-01/IN-02/IN-04/IN-05/IN-07 | 递归扫描并按 kind 分类 `.md/.canvas/.base` 与附件；默认忽略 `.git/.obsidian/.trash/node_modules/.quartz-go-cache/.DS_Store/__pycache__`；路径 NFC + 小写归一；符号链接跳过；附件只拷贝被引用项（来自笔记链接、图片、Canvas 节点）。 |
| IN-03 | 读取 `.obsidian/app.json` 的 `strictLineBreaks`；`useMarkdownLinks`/`attachmentFolderPath`/`newLinkFormat` 也解析进结构体，但渲染中只消费 `strictLineBreaks`。 |
| CFG-01/CFG-03/CFG-04 | `site/vault/out/ignore/publish/markdown/features/graph/explorer/footer/dev` 配置；YAML 未知字段报错；枚举与年份做校验；无持久缓存故无「缓存失效 key」。 |
| MD-01..MD-12、MD-15、MD-16、MD-20 | frontmatter、段落换行（`strictLineBreaks`）、标题锚点去重、强调/删除线/行内代码、`==高亮==`（内容按纯文本，不解析内嵌格式）、注释（行内/跨行）、任务列表（`[ ]`/`[x]` 渲染为 disabled 复选框，未知状态按文本）、GFM 表格（含单元格内 wikilink）、引用/callout（类型、折叠、嵌套、自定义标题）、代码块与 chroma 高亮、普通链接/图片重写、Mermaid（客户端渲染，失败回退源码）、原始 HTML（`allow`/`escape`）、标签（`#tag`、嵌套、frontmatter 合并）。 |
| LINK-01、LINK-02、LINK-04、LINK-05、LINK-06、LINK-07、LINK-08 | wikilink 全部变体与相对路径；按路径/后缀/文件名/别名查找，同目录优先→浅层→短路径→字典序；broken/ambiguous/unpublished 分类与不可点击占位；note 全文/`#Heading`/`#^block` 嵌入与 maxDepth=5 环检测；图片/音视频/PDF/其他附件嵌入；`|300x200` 尺寸与 alt；嵌入链接按原文档上下文解析并计入反链与图边；未发布链接不生成可点击 href。 |
| BL-01、BL-02、BL-05 | 构建期反链索引，记录 source/snippet/kind/anchor；页面右侧栏按来源分组列出（模板只渲染来源标题链接，`items` 片段在模板中未输出）；嵌入、嵌入型 Markdown 链接与 Markdown 内链计入，自引用跳过。 |
| GR-01、GR-02、GR-04、GR-05、GR-06、GR-07 | `graph.json` 节点=发布页+附加页+标签节点（`graph.showTags`/`removeTags`），边去重为无向对，含度/顶层目录分组/确定性初始布局（>1200 节点网格回退）；客户端 d3-force 实时模拟、拖拽钉住与回弹、hover 高亮、点击导航、滚轮缩放、pinch、平移、双击适配；局部图 1 跳 + 全局图。 |
| SR-01、SR-03 | `static/contentIndex.json` 与搜索浮层：`Ctrl/Cmd+K`、`/`、`Esc`、上下键、`Enter`、Tab 循环、ARIA combobox/listbox/option/dialog、片段高亮与预览。索引字段只有 slug/url/title/tags/content（无 heading 层级/别名/路径/日期字段；正文截断 20000 rune）。 |
| SITE-01、SITE-02、SITE-03、SITE-04、SITE-05、SITE-07、SITE-08、SITE-10、SITE-11、SITE-12 | URL 与目录/标签页、自动首页、404、`.nojekyll`、favicon；三栏布局 + TOC（h1–h3、至少 2 条、scrollspy）+ 反链 + 属性；主题持久化与 `prefers-color-scheme`；附件按引用拷贝，嵌入图片与 PDF iframe 带 `loading="lazy"`（普通 Markdown 图片不带）；排序确定；chroma 明暗；无框架 vanilla JS、KaTeX/Mermaid 按需加载；SPA（`X-Quartz-Go: spa` 请求头，无 JS 退化为多页）；悬停预览（约 120ms、`.popover-hint`、`data-no-popover`）。 |
| FMT-01、FMT-02、FMT-03、FMT-06、FMT-07 | 附件按类型渲染；`.canvas` 只读渲染（text/file/link/group、边/颜色/箭头、平移缩放全屏、subpath 小节、危险 scheme 中和、同页锚点归一、键盘可达）；`.base` 子集（table/cards/list、`filters`、`formulas`、`order`、`sort`、`limit`、`file.hasTag/file.inFolder/file.hasProperty/icon/if` 与 `.contains/.startsWith/.endsWith`）；属性区（tags 置顶、pill/文本、隐藏保留字段与 `excalidraw-*`/`kanban-*`）；`.obsidian/types.json` 未读取。 |
| PUB-01、PUB-02、PUB-04 | include/exclude glob + frontmatter rules；未发布链接标记；`--json-report` 的 `stats`/`doctor`/`timings` 与 `qg doctor` 人类可读报告。 |
| BUILD-01、BUILD-02、BUILD-05、BUILD-06、BUILD-09 | scan→parse→publish→resolve→render→emit 分阶段计时；解析/渲染按 `runtime.NumCPU()` 并行（**无 `--concurrency` 参数**）；输出先写内存再清空旧目录（拒绝 `/`、vault 及其祖先），避免失败破坏旧产物；watch 去抖 180ms 全量重建，`serve` 带 `no-cache` 与 404 回退；`--profile` 输出阶段耗时。 |
| CLI | `qg build/doctor/serve/version`；`--config/--vault/--out/--profile/--json-report`；`serve --port/--host/--no-watch`。 |
| NFR 部分/AC-03/AC-04/AC-06/AC-07 | 确定性排序与无时间戳输出；图数据确定性单测；端到端 fixture；离线资源随二进制分发（默认 `<head>` 仍含 Google Fonts 外链）。 |

### 12.2 缺失或与 1.0 原文有差异的部分

- **增量与缓存**：`IN-06`、`BUILD-03`、`BUILD-04`、`BUILD-07`、`BUILD-08`、`CFG-04` 全部未实现；每次全量扫描/解析/渲染。`.quartz-go-cache` 只在忽略列表里。
- **并发参数**：`BUILD-02` 的 `--concurrency` 未提供，并行度固定为 CPU 核数。
- **SSE 与 dev server**：`BUILD-06` 只做 fsnotify 去抖全量重建，无 SSE 推送；`serve` 无 base path 选项。
- **链接与图**：`LINK-03` 的 `permalink`/别名重定向页未做；`BL-03` 未链接提及、`BL-04` 出链列表、`BL-06` 反链 JSON 导出未做；`GR-03` 图过滤语法/孤立点/箭头/分组颜色/`.obsidian/graph.json` 导入未做；`GR-08` 附件节点未做；图标签节点已实现（可视为超出原 P2 范围）。
- **搜索**：`SR-02` 的 CJK bigram 倒排未实现（改为全量 `contentIndex.json` + 客户端子串匹配）；`SR-04` 过滤语法未做；`SR-05` 索引分片/缓存未做；`SR-06` 中文查询回归测试未单独建立。
- **页面与站点**：`SITE-06` 的 canonical/OG/RSS/Atom/sitemap/robots 未做；`SITE-09` 压缩/`--minify` 未做；`SITE-01` 标签页对子标签的聚合未做；`SITE-04` 的 TOC 只到 h3 且少于两条不显示（与需求原文「TOC + scrollspy」有细节差异）。
- **Firefox/浏览器细节**：`SITE-11` SPA 已实现但无配置之外的退化测试记录。
- **Obsidian 语法**：`MD-13` 行内脚注 `^[text]` 未实现（仅引用式脚注）；`MD-17` Obsidian URI 未做特殊样式；`MD-18` 只支持段落末尾块 ID，列表项块 ID 未实现；`MD-19` Dataview 行内字段未实现；`MD-11` 行号可选未实现；`MD-16` 只有 `allow`/`escape` 两种模式。
- **链接解析与嵌入**：`LINK-09` `resolved.json` 未实现；`LINK-03` alias 重定向页未实现；`LINK-05` 的 `![[x.canvas]]` 不展开（作为普通链接输出）；Canvas link 节点外部危险 scheme 中和到 `#`，无额外提示。
- **文件格式**：`FMT-04` Excalidraw、`FMT-05` Kanban 未实现（只有忽略前缀 / 模板过滤）；`.obsidian/types.json` 未读取；`.canvas` 的 `![[x.canvas]]` 嵌入未实现。
- **发布**：`PUB-03` 标签页隐藏/暴露配置未实现。
- **CLI 与安全**：`qg init` 未实现；`--strict`（2 退出码）未实现；`--clean/--force` 未实现；配置仅做字段名/枚举/年份校验，不做行号级 schema 报错。
- **扩展点**：`EXT-01` 模板覆盖目录未实现（只有 `custom.scss`、`custom-head.html`、`static/` 三个约定入口）；`EXT-02` Go 扩展点未定义。
- **NFR**：`go test -bench`、10k 合成 vault 压测报告、黄金样本与 Obsidian ground-truth 对比未落地；`BUILD-09` 只有阶段耗时、无最慢文件 Top N。
- **里程碑 M4/M5 原列**：Kanban、行内脚注、SEO（RSS/sitemap）、Excalidraw、模板覆盖仍未做；Canvas、属性区、Bases 子集已完成。
