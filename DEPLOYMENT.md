# Quartz-Go GitHub Pages 部署指南

## 📋 自动部署流程

本项目使用 **GitHub Actions** 自动构建并发布静态网站到 GitHub Pages。

### 工作流程 (`.github/workflows/deploy-pages.yml`)

```mermaid
graph LR
    A[Push to master] --> B[Build quartz-go binary]
    B --> C[Build docs vault]
    C --> D[Upload artifacts]
    D --> E[Deploy to Pages]
    E --> F[Site Live!]
```

**触发条件**:
- ✅ 每次 `push` 到 `master` 分支
- ✅ 手动触发 (`workflow_dispatch`)

**输出结果**:
- 自动发布到 `https://your-username.github.io/quartz-go/`

## 🔧 配置步骤

### 1. 初始化仓库 (首次设置)

```bash
# 在你的电脑上
cd /home/yychi/Documents/deepseek-harness/quartz-go

# 提交所有更改
git add .
git commit -m "feat: add GitHub Pages deployment config"
git push origin master
```

### 2. 启用 GitHub Pages

在 GitHub Web 界面中操作:

1. 进入仓库 → **Settings** → **Pages**
2. **Source** 选择: **GitHub Actions**
3. **Branch**: `gh-pages` (如果需要手动分支) 或 `main` (默认)
4. **Folder**: `/ (root)`

### 3. 访问站点

构建完成后，你的站点将自动部署到:

```
https://<username>.github.io/<repo-name>/
```

例如: `https://yychi.github.io/quartz-go/`

## 🎯 部署内容

**自动部署的内容**:
- ✅ `docs/` 目录的所有文档
- ✅ 生成的 HTML 页面
- ✅ 搜索索引 (`search-index.json`)
- ✅ CSS 和 JS 静态资源
- ✅ 图片等资源

**不会部署**:
- ❌ `.git` 目录
- ❌ 源代码 (`internal/`, `cmd/`)
- ❌ 开发配置文件

## 🔄 手动触发部署

如果希望立即部署而无需等待 push:

1. 进入仓库 → **Actions** 标签页
2. 点击 **"Build and Deploy to GitHub Pages"** workflow
3. 点击 **"Run workflow"** 按钮
4. 选择 branch: `master`
5. 点击 **"Run workflow"** 确认

## 🐛 故障排查

### 部署失败

检查 **Actions** 面板中的运行日志:
- 确保 `go-version` 正确
- 检查 `libsass-dev` 是否安装成功
- 验证 `docs/` 目录存在且有 markdown 文件

### 页面 404

可能原因:
1. 部署还未完成 (查看 Actions 状态)
2. URL 路径错误 (确保无 trailing slash)
3. 自定义 domain 未配置 DNS

### 想改回 gh-pages 分支方式

修改 `.github/workflows/deploy-pages.yml`:
- 改用 `actions/deploy-pages@v4` 的替代方案
- 或者使用 `peaceiris/actions-gh-pages@v4`

## 📝 定制域名

如果你想使用自定义域名:

1. 准备一个域名 (如 `quartz.yoursite.com`)
2. 在 GitHub 仓库 **Settings** → **Pages** 中添加 Custom Domain
3. 在域名提供商处配置 CNAME 记录:
   ```
   Type: CNAME
   Name: @ (or your-subdomain)
   Value: <username>.github.io
   TTL: Auto
   ```

## 🎨 高级配置

### 调整构建参数

编辑 `.github/workflows/deploy-pages.yml`:

```yaml
- name: Build documentation site
  run: |
    ./cmd/qg/qg build \
      --vault docs \
      --out public \
      --config .github/pages-config.yaml
```

可以添加额外的参数来控制构建行为。

### 添加环境变量

```yaml
env:
  DOCS_VAULT_PATH: docs
  BUILD_TIMEOUT: "300s"
  
steps:
  - name: Build
    run: |
      export VAULT=$DOCS_VAULT_PATH
      ./qg build --vault $VAULT --timeout $BUILD_TIMEOUT
```

## 📊 监控与统计

GitHub Pages 提供基本统计:

1. **流量监控**: https://github.com/<user>/<repo>/network
2. **构建历史**: Actions 标签页
3. **性能分析**: Chrome DevTools Lighthouse

---

**最后更新**: 2027-01-01
**维护者**: [@yychi](https://github.com/yychi)
