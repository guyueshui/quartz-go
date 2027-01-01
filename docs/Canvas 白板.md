---
title: Canvas 白板
aliases: [canvas, infinite-canvas, mind-map]
tags: [docs, features, visualization]
---

无限画布实现知识可视化与脑图绘制。

## 🖼️ Canvas 是什么

Canvas 是 Quartz-Go 的**无限自由画布**功能，支持：
- 节点间自由连线（类似 Miro/FigJam）
- Markdown 内容嵌入
- D3.js 驱动的力导向图谱
- 实时缩放和平移
- 响应式布局

## 📝 基本用法

### 创建 Canvas 文件

新建 `canvas.md`：

```yaml
---
title: 项目脑图
type: canvas
layout: force      # 布局算法
nodes:
  - id: root
    x: 400
    y: 300
    width: 200
    title: "核心概念"
    content: |
      # 核心概念
      
      这里是主节点的描述内容...
    properties:
      tag: main
      status: active
  
  - id: node1
    x: 600
    y: 200
    width: 150
    title: "分支一"
    content: "# 分支一\n相关说明..."
  
  - id: node2
    x: 200
    y: 200
    width: 180
    title: "分支二"
    content: "# 分支二\n更多信息..."
links:
  - source: root
    target: node1
    label: "继承关系"
    type: solid
    
  - source: root
    target: node2
    label: "对比关系"
    type: dashed
---
```

在浏览器访问该页面即可看到交互式画布！

## 🔧 节点配置

### 节点属性

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `id` | string | ✅ | 唯一标识符 |
| `x`, `y` | number | ❌ | 初始位置（像素） |
| `width` | number | ❌ | 节点宽度（px） |
| `height` | number | ❌ | 节点高度（px） |
| `title` | string | ❌ | 标题（显示在顶部） |
| `content` | string | ❌ | Markdown 内容 |
| `properties` | object | ❌ | 自定义键值对 |

### 高级属性

#### 样式控制

```yaml
properties:
  shape: rectangle | circle | diamond | document | image
  fill: #ff6b6b       # 背景色
  stroke: #333        # 边框色
  stroke-width: 2     # 边框粗细
  shadow: true        # 启用阴影
  icon: 🚀            # Emoji 图标
```

#### 尺寸约束

```yaml
minWidth: 120
maxWidth: 400
minHeight: 80
autoSize: true       # 根据内容自动调整
collapsible: true    # 支持折叠
```

#### 交互设置

```yaml
draggable: true      # 可拖动
resizable: true      # 可调整大小
editable: true       # 双击编辑内容
readOnly: false      # 只读模式
zIndex: 10           # 叠放顺序
```

## 🔗 连线配置

### 基础连线定义

```yaml
links:
  - source: "node-id"       # 源节点 ID
    target: "target-id"     # 目标节点 ID
    label: "连接标签"       # 可选文本
    type: solid | dashed | dotted
    color: "#075db3"        # 线条颜色
    strokeWidth: 2          # 线宽
    curve: 0.4              # 曲线程度（0 直线，1 最大弯曲）
```

### 多向连接

支持一对多或多对一：

```yaml
links:
  - source: "root"
    target: "node1"
  - source: "root"
    target: "node2"
  - source: "node3"
    target: "node2"        # 跨分支连接
```

### 连接属性

```yaml
properties:
  arrowhead: classic      # 箭头样式
  dashPattern: "5,5"      # 虚线模式
  animating: true         # 动画效果
  z-index: 5             # 连接线层级
```

## 🎨 布局算法

### Force 布局（默认）

基于物理模拟的力导向图：

```yaml
layout: force
physics:
  gravity: 0.05       # 引力强度
  charge: -100        # 节点斥力
  linkDistance: 150   # 理想边长
  friction: 0.9       # 摩擦系数
  springLength: 200   # 弹簧长度
  damping: 0.5        # 阻尼
```

优点：自动生成美观的环形/树状布局

### Grid 网格布局

规则网格排列：

```yaml
layout: grid
grid:
  columns: 4
  rowHeight: 120
  columnGap: 50
  align: start | center | end
```

适用于组织结构图或列表展示

### Tree 树形布局

层次化结构：

```yaml
layout: tree
direction: LR | RL | TB | BT    # Left-to-Right etc.
levelSeparation: 100
nodeSeparation: 80
indent: 20
```

适用场景：目录树、流程图

### Circular 圆形布局

放射状分布：

```yaml
layout: circular
radius: 200
centerX: 400
centerY: 300
clockwise: true
```

适合主题聚类展示

## 🎯 高级功能

### 自动分组

根据属性自动分类节点：

```yaml
groups:
  - key: "project"
    field: properties.project
    color: "#3b82f6"
    
  - key: "status"
    field: properties.status
    mapping:
      active: green
      pending: yellow
      done: blue
```

### 条件渲染

动态显示内容：

```yaml
nodes:
  - id: secret
    content: |
      {{ if .hidden }}
      # 机密信息
      仅管理员可见内容
      {{ end }}
```

### 外部数据联动

从其他页面引用数据：

```yaml
sources:
  - from: "../tasks.md"
    filter: status == "open"
    map:
      id: file.path
      title: props.title
      tags: props.tags
```

### 事件监听

```javascript
// 全局脚本注入
window.addEventListener('canvas-ready', function(e) {
  const canvas = e.detail;
  
  // 点击节点
  canvas.on('node-click', (nodeId) => {
    console.log('Clicked:', nodeId);
  });
  
  // 拖拽结束
  canvas.on('drag-end', (nodeId, x, y) => {
    saveNodePosition(nodeId, x, y);
  });
});
```

## 🛠️ 工具栏功能

Canvas 页面底部内置操作面板：

### 主要功能按钮

| 按钮 | 快捷键 | 功能 |
|------|--------|------|
| Zoom In | `+` / `Ctrl++` | 放大画布 |
| Zoom Out | `-` / `Ctrl+-` | 缩小画布 |
| Fit to Screen | `F` | 自适应视图 |
| Reset View | `R` / `Esc` | 重置到原点 |
| Auto Layout | `A` | 自动布局刷新 |
| Export SVG | `Ctrl+E` | 导出为矢量图 |
| Print | `Ctrl+P` | 打印画布 |

### 右键菜单

- 添加新节点
- 删除选中元素
- 清理连接线
- 批量选择
- 切换布局模式

## 💡 最佳实践

### 性能优化

对于大量节点（>100）：

1. **分块加载**: 使用虚拟滚动只显示可视区域
2. **简化内容**: 减少每个节点内的 Markdown 复杂度
3. **延迟渲染**: 非关键节点懒加载
4. **分组缓存**: 重复使用的节点模板预编译

### 协作建议

团队使用时推荐：

```yaml
settings:
  collaboration:
    enabled: true
    mode: real-time  # 实时同步
    timeout: 30s     # 断连检测间隔
    
  versioning:
    auto_save: true
    history_limit: 50
    
  permissions:
    admin: ["alice", "bob"]
    editor: team_members
    viewer: everyone
```

### 版本控制技巧

1. 将 canvas 定义为 YAML frontmatter + JSON
2. 使用语义化版本标注重大变更
3. 保存导出备份（SVG/PNG）作为归档

<div class="callout is-tip">
**提示**: Canvas 支持双向链接，节点中的 `[[页面]]` 会自动解析为内部链接。
</div>

## 🐛 故障排除

### Q: 节点渲染重叠怎么办？

A: 检查以下几点：
1. 各节点的 `x,y` 坐标是否冲突
2. 调整 `linkDistance` 参数增加间距
3. 重新运行 `Auto Layout`

### Q: 连线不显示？

A: 确认：
1. source/target 的 ID 是否正确存在
2. links 数组格式是否符合规范
3. 浏览器控制台无 JavaScript 错误

### Q: 性能卡顿如何解决？

A: 尝试：
1. 减少节点总数（分页/分组）
2. 禁用不必要的动画效果
3. 升级浏览器或使用桌面端

## 🎬 完整示例

一个项目管理看板：

```yaml
---
title: 2027 项目开发计划
type: canvas
layout: force
physics:
  gravity: 0.03
  charge: -50
  linkDistance: 120
  
nodes:
  - id: project-2027
    x: 500
    y: 300
    width: 250
    title: "🚀 2027 年开发计划"
    content: |
      # 年度规划
      
      ## 核心目标
      - 重构 quartz-go 内核
      - 扩展插件生态
      - 提升性能指标
      
      点击查看 [[快速开始]] 了解详情。
    properties:
      priority: high
      owner: @lead
      
  - id: feature-refactor
    x: 700
    y: 150
    width: 200
    title: "🔧 内核重构"
    content: |
      ### 目标
      - 代码缩减 30%
      - API 兼容性 100%
      - 单元测试覆盖率 > 80%
      
      详见 [CI-CD 集成](./CI-CD 集成) 流程。
    properties:
      milestone: Q1
      assignee: "@team-a"
      
  - id: feature-plugins
    x: 300
    y: 150
    width: 220
    title: "🧩 插件生态"
    content: |
      ### 扩展方向
      - Office 集成
      - 数据库同步
      - AI 辅助写作
      
      参考 [Bases 页面](./Bases 页面) 实现方案。
    properties:
      milestone: Q2
      sponsor: "@cto"
      
links:
  - source: project-2027
    target: feature-refactor
    label: "第一季度"
    color: "#22c55e"
    
  - source: project-2027
    target: feature-plugins
    label: "第二季度"
    color: "#3b82f6"
```

[返回文档中心](./index) • [Bases 页面](./Bases 页面) ← • [[开发指南]] →
