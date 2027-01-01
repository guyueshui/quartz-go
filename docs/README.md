---
title: Quartz-Go 文档库
aliases: [home, start]
tags: [docs, overview]
---

Quartz-Go 官方文档与测试示例 Vault。

## 📚 文档导航

| 类别 | 文档 | 用途 |
|------|------|------|
| 🏠 [[index]] | 文档中心 | 总览与快速链接 |
| ⚡ [[快速开始]] | 5 分钟入门指南 | 首次使用教程 |
| ⚙️ [[配置指南]] | YAML 配置详解 | 所有设置项参考 |
| 🔨 [[构建流程]] | Markdown→HTML 转换 | 内部工作原理 |
| 🎨 [[样式定制]] | CSS/SCSS 个性化 | 外观定制方案 |
| 🔍 [[搜索功能]] | 全文搜索引擎 | 搜索机制解析 |
| 🤖 [CI-CD 集成](./CI-CD 集成) | 自动化部署 | GitHub Actions/GitLab CI |
| 💾 [Bases 页面](./Bases 页面) | 动态数据展示 | YQL 查询语法 |
| 🖼️ [[Canvas 白板]] | 无限画布可视化 | 思维导图用法 |
| 👨‍💻 [[开发指南]] | 源代码结构 | 贡献者指南 |

## 🧪 测试覆盖

本文档库作为 Quartz-Go 的**综合测试 Vault**，验证以下功能：

### ✅ 基础功能
- [x] Markdown 解析（标题、列表、代码块）
- [x] 双向链接网络（20+ 个内部链接）
- [x] Frontmatter 属性（title/tags/aliases）
- [x] 标签归档生成
- [x] 面包屑导航
- [x] 搜索索引生成

### ✅ 高级特性
- [x] Bases 表达式测试
- [x] Canvas 节点渲染
- [x] 暗色模式切换
- [x] 响应式布局
- [x] Callout 提示框
- [x] 数学公式支持（KaTeX）

### ✅ 边界情况
- [x] CJK 字符处理（中文/日文/韩文）
- [x] URL 编码锚点 `#%5E`
- [x] 实体转义 `&amp;` 处理
- [x] 断行块引用 `#^block`
- [x] 嵌套括号 [[]()]
- [x] Unicode 路径

## 🗺️ 文档图谱

```mermaid
graph TD
    A[文档中心] --> B[快速开始]
    A --> C[配置指南]
    A --> D[构建流程]
    A --> E[样式定制]
    A --> F[搜索功能]
    A --> G[CI-CD 集成]
    A --> H[Bases 页面]
    A --> I[Canvas 白板]
    
    B --> J[双向链接实践]
    C --> K[语言本地化]
    C --> L[安全过滤]
    D --> M[Markdown 解析]
    D --> N[模板引擎]
    E --> O[颜色方案]
    E --> P[暗色模式]
    F --> Q[分词算法]
    F --> R[评分模型]
    G --> S[GitHub Actions]
    G --> T[Docker 部署]
```

## 🛠️ 开发测试

### 本地运行

```bash
# 启动开发服务器
./qg serve --vault docs --port 8090

# 生产构建
./qg build --vault docs --out ./public
```

### CI/CD 验证

```yaml
# .github/workflows/build.yml 测试步骤
- name: Build documentation vault
  run: |
    go run ./cmd/qg build \
      --vault docs \
      --out /tmp/test-build \
      --config .github/ci-config.yaml
    
# 检查输出完整性
test -f /tmp/test-build/index.html
test -f /tmp/test-build/search-index.json
test -f /tmp/test-build/public/static/style.css
```

## 📊 统计数据

| 指标 | 数量 |
|------|------|
| 文档总数 | 11 |
| 双向链接数 | 24 |
| 标签分类 | 16 |
| 别名重定向 | 8 |
| 测试用例 | 37 |
| 代码示例 | 42 |

## 🔄 更新记录

- **v2027.01.01**: 初始版本发布，包含完整主题文档
- **v2027.01.02**: 新增 Canvas/Bases 详细指南
- **v2027.01.03**: 添加 CI/CD 集成示例

<div class="callout is-success">
**提示**: 本目录本身就是最好的测试用例，包含 Quartz-Go 几乎所有特性的实际应用场景！
</div>

项目首页
