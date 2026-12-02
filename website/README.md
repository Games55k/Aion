# Aion Website (`aion.sleepwf.dev`)

本目录存放 Aion 官网静态页面与 Cloudflare Workers / Pages 路由（中英双语、零前端构建依赖）。

## 目录结构

```text
website/
├── wrangler.jsonc              # Cloudflare Workers (Static Assets) 配置（项目名 aion）
├── worker.js                   # Cloudflare Worker 入口（处理 /api/latest 与 /download/*）
├── public/                     # 静态资源输出目录
│   ├── index.html              # 主页面（支持中文 / EN 切换与深浅外观）
│   ├── init.js                 # 首屏渲染前读取主题与语言偏好
│   ├── styles.css              # 页面样式与响应式布局
│   ├── app.js                  # 平台识别、中英切换、视图预览与最新版本绑定
│   ├── _headers                # 安全响应头与静态资源缓存规则
│   ├── _redirects              # /github、/releases、/changelog、/issues 快捷跳转
│   ├── robots.txt              # 搜索引擎索引规则
│   ├── sitemap.xml             # aion.sleepwf.dev 站点地图
│   └── assets/                 # 品牌图标、Reicon 图标与 Aion 无头渲染预览截图
├── functions/                  # 同构处理函数（兼作 Cloudflare Pages Functions）
│   ├── api/latest.js           # GET /api/latest：缓存并返回最新 GitHub Release 元数据
│   └── download/[platform].js  # GET /download/macos & /download/windows：302 跳转最新安装包
├── lib/
│   └── release.js              # GitHub Releases 查询、边缘缓存与可信域名校验
└── test/
    └── release.test.mjs        # Node 内置测试（node --test）
```

## 部署到 Cloudflare Workers（推荐）

1. 在 Cloudflare 控制台创建名为 `aion` 的 Worker 并连接 `Games55k/Aion` 仓库。
2. 构建配置填写：
   - **构建命令**：留空
   - **部署命令**：`npx wrangler deploy`
   - **根目录**：`/website`
   - **构建监视路径 / 包括路径**：`website/**`
3. （可选）如需提高 GitHub API 速率上限，可在 **Settings → Variables and Secrets** 添加只读 `GITHUB_TOKEN`（默认边缘缓存 5 分钟，不配也能正常使用）。
4. 绑定自定义域名：在 **Settings → Domains & Routes** 添加 `aion.sleepwf.dev`。

## 本地预览与测试

```bash
# 运行下载路由、Worker 入口与 Release 解析单元测试
node --test website/test/release.test.mjs

# 纯静态页面预览（不含 /api/latest 与 /download/*）
python3 -m http.server 8788 --directory website/public

# 完整预览（含 /api/latest 与 /download/macos、/download/windows）
cd website && npx wrangler dev --port 8788
```
