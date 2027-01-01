---
title: CI/CD 集成
aliases: [cicd, github-actions, automation]
tags: [docs, devops]
---

自动化部署 Quartz-Go 站点到生产环境。

## 🚀 GitHub Actions 快速上手

### 基础配置

在 `.github/workflows/build.yml` 中创建：

```yaml
name: Build and Deploy

on:
  push:
    branches: [ master ]
  pull_request:
    branches: [ master ]

jobs:
  build:
    runs-on: ubuntu-latest
    
    steps:
      - uses: actions/checkout@v4
      
      - name: Setup Go
        uses: actions/setup-go@v5
        with:
          go-version: '1.27.3'
      
      - name: Build quartz-go
        run: |
          cd cmd/qg && go build -o ../qg .
          
      - name: Test vault
        run: |
          ./qg build --vault docs --out public
          
      - name: Deploy to Pages
        uses: peaceiris/actions-gh-pages@v4
        if: github.ref == 'refs/heads/master'
        with:
          personal_token: ${{ secrets.GITHUB_TOKEN }}
          publish_dir: ./public
```

### 多平台构建

支持 Windows/Linux/macOS：

```yaml
jobs:
  build-cross-platform:
    strategy:
      matrix:
        os: [ubuntu-latest, windows-latest, macos-latest]
    
    runs-on: ${{ matrix.os }}
    
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
      - name: Build for ${{ matrix.os }}
        run: go build ./cmd/qg
```

## 🔧 GitLab CI / Jenkins

### GitLab CI 配置

`.gitlab-ci.yml`:

```yaml
stages:
  - build
  - deploy

build:
  stage: build
  image: golang:1.27.3
  script:
    - cd cmd/qg && go build -o qg .
    - ./qg build --vault docs --out public
  artifacts:
    paths:
      - public/

deploy:
  stage: deploy
  script:
    - rsync -avz public/ user@server:/var/www/quartz
  only:
    - master
```

### Docker 化部署

Dockerfile:

```dockerfile
# Stage 1: Build quartz-go
FROM golang:1.27.3 AS builder
WORKDIR /app
COPY cmd/cmd.go .
RUN go build -o quartz-go .

# Stage 2: Run static site server  
FROM nginx:alpine
COPY --from=builder /app/quartz-go /usr/local/bin/
COPY public/ /usr/share/nginx/html/
EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]
```

构建镜像：

```bash
docker build -t quartz-go .
docker run -p 8080:80 quartz-go
```

## 📦 部署策略

### A/B Testing 切换

```yaml
deploy-staged:
  script:
    - ./qg build --out staging/
    - cp staging/index.html index.html.bak
    - mv index.html staging/index.html.old
    - mv staging/index.html index.html
    - sleep 3600  # 观察 1 小时
    - if test_failure; then mv index.html.bak index.html; fi
```

### 蓝绿部署

```bash
#!/bin/bash
# blue-green-deploy.sh

NEW_COLOR="green"
OLD_COLOR="blue"

./qg build --out /srv/quartz-$NEW_COLOR
ln -sfn /srv/quartz-$NEW_COLOR /srv/quartz-active
systemctl reload nginx  # 切换流量
echo "Deployed to $NEW_COLOR environment"
```

## 🎯 自动发布流程

### 版本标记自动化

`.github/workflows/release.yml`:

```yaml
name: Release on Tag

on:
  push:
    tags:
      - 'v*'

jobs:
  release:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      
      - name: Build binary
        run: |
          cd cmd/qg && GOOS=linux GOARCH=amd64 go build -o quartz-go-linux
      
      - name: Create Release
        uses: softprops/action-gh-release@v1
        with:
          files: |
            quartz-go-linux
          generate_release_notes: true
```

### 通知集成

Slack/钉钉通知：

```yaml
- name: Notify Slack
  if: always()
  run: |
    curl -X POST -H 'Content-type: application/json' \
      --data '{"text":"Build ${GITHUB_RUN_NUMBER}: ${GITHUB_REF} - ${STATUS}"}' \
      ${{ secrets.SLACK_WEBHOOK_URL }}
```

## ⚙️ 环境变量与密钥

### 敏感信息保护

使用 GitHub Secrets：

```yaml
env:
  VAULT_PATH: ${{ secrets.VAULT_PATH }}
  DEPLOY_HOST: ${{ secrets.DEPLOY_HOST }}
  
steps:
  - name: Deploy via SSH
    uses: appleboy/ssh-action@v1.0.0
    with:
      host: ${{ secrets.DEPLOY_HOST }}
      username: ${{ secrets.USERNAME }}
      key: ${{ secrets.SSH_PRIVATE_KEY }}
      script: |
        cd ~/quartz
        git pull origin master
        ./restart.sh
```

### 多环境配置

```yaml
environment:
  production:
    url: https://your-site.com
    variables:
      CONFIG_FILE: production.yaml
  staging:
    url: https://staging.your-site.com
    variables:
      CONFIG_FILE: staging.yaml
```

## 🔍 质量门禁

### 必须通过的检查

```yaml
checks:
  - name: Unit Tests
    command: go test ./...
    
  - name: Code Format
    command: |
      if [ -n "$(gofmt -l cmd internal)" ]; then
        echo "Please format code first"
        exit 1
      fi
      
  - name: Security Scan
    command: govulncheck ./...
    
  - name: Search Index Check
    command: |
      ./qg doctor --vault docs
      test $(grep -c broken public/*.html) -eq 0
```

### 性能阈值

```yaml
performance:
  max_build_time: 300s  # 构建时间上限
  max_output_size: 500M # 输出目录大小限制
  
monitoring:
  metric_endpoint: http://localhost/metrics
  thresholds:
    search_latency_p95: 50ms
    page_load_time: 1s
```

## 📊 监控与告警

### Prometheus 指标

Quartz-Go 可暴露监控端点：

```go
// internal/monitor/http.go
http.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
  prometheus.WriteTo(w, metrics)
})
```

Prometheus 配置：

```yaml
scrape_configs:
  - job_name: 'quartz'
    static_configs:
      - targets: ['quartz-host:8090']
    metrics_path: '/metrics'
```

### 日志聚合

Fluentd + Elasticsearch:

```yaml
logging:
  driver: fluentd
  options:
    fluentd-address: "fluentd.example.com:24224"
    tag: quartz-builds
```

## 🛠️ 故障恢复

### 自动回滚策略

```yaml
deploy:
  retry:
    attempts: 3
    delay: 5m
    
  rollback:
    if_failed: true
    trigger: health_check_fails
    wait_after_rollback: 15m
```

### 健康检查

```yaml
health_check:
  endpoint: "/health"
  timeout: 30s
  interval: 60s
  failure_threshold: 3
  
script: |
  curl -f http://localhost/health || exit 1
  wget -qO- http://localhost/ | grep -q "site title"
```

## 💡 最佳实践总结

1. **增量构建**: 仅修改变更文件（需自定义脚本）
2. **并行测试**: 将测试拆分为多个作业加速流程
3. **缓存依赖**: `actions/cache@v4` 缓存 Go modules
4. **语义化版本**: 标签格式 `v1.2.3` 用于发布
5. **灰度发布**: 小流量验证后再全量
6. **监控全覆盖**: 构建时间/成功率/页面加载指标

<div class="callout is-tip">
**提示**: 使用本项目的 `docs/` 目录作为测试 vault，确保所有新功能都能正常工作！
</div>

[返回文档中心](./index) • [[搜索功能]] ← • [[开发指南]] →
