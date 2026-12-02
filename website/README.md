# Aion Website (`aion.sleepwf.dev`)

本目录存放 Aion 官网静态页面与 Cloudflare Pages Functions（中英双语、零前端构建依赖）。

## 目录结构

```text
website/
├── public/                     # Cloudflare Pages 静态输出目录
│   ├── index.html              # 主页面（支持中文 / EN 切换与深浅外观）
│   ├── init.js                 # 首屏渲染前读取主题与语言偏好
│   ├── styles.css              # 页面样式与响应式布局
│   ├── app.js                  # 平台识别、中英切换、视图预览与最新版本绑定
│   ├── _headers                # 安全响应头与静态资源缓存规则
│   ├── _redirects              # /github、/releases、/changelog、/issues 快捷跳转
│   ├── robots.txt              # 搜索引擎索引规则
│   ├── sitemap.xml             # aion.sleepwf.dev 站点地图
│   └── assets/                 # 品牌图标与 Aion 无头渲染预览截图
├── functions/                  # Cloudflare Pages Functions（自动识别）
│   ├── api/latest.js           # GET /api/latest：缓存并返回最新 GitHub Release 元数据
│   └── download/[platform].js  # GET /download/macos & /download/windows：302 跳转最新安装包
├── lib/
│   └── release.js              # GitHub Releases 查询、边缘缓存与可信域名校验
└── test/
    └── release.test.mjs        # Node 内置测试（node --test）
```

## 部署到 Cloudflare Pages

1. 在 Cloudflare 控制台进入 **Workers & Pages → Create → Pages → Connect to Git**，选择 `Games55k/Aion` 仓库。
2. 构建配置填写：
   - **Root directory (advanced)**：`website`
   - **Build command**：留空
   - **Build output directory**：`public`
   - **Build watch paths**（可选，推荐）：Include 填入 `website/**`，避免仅修改 Go 代码时重复构建官网。
3. （可选）如需提高 GitHub API 速率上限，可在 **Settings → Environment variables** 添加只读 `GITHUB_TOKEN`（默认边缘缓存 5 分钟，不配也能正常使用）。
4. 绑定自定义域名：在项目的 **Custom domains** 中添加 `aion.sleepwf.dev`（域名托管在 Cloudflare 时会自动创建 CNAME 记录并签发 HTTPS 证书）。

## 本地预览与测试

```bash
# 运行下载路由与 Release 解析单元测试
node --test website/test/release.test.mjs

# 纯静态页面预览（不含 Pages Functions）
python3 -m http.server 8788 --directory website/public

# 完整预览（含 /api/latest 与 /download/macos、/download/windows Functions）
cd website && npx wrangler pages dev public --port 8788
```
