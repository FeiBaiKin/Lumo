# Lumo

用 Go 编写的现代化开源 CMS：静态编译的服务端二进制配合外置的 `web/`（React SPA 后台）、
`themes/`（服务端模板渲染访客前台）与 `plugins/`（WASM 插件沙箱），便于主题更换与插件扩展。

> **1.0 正式版已发布**（[Releases](https://github.com/FeiBaiKin/Lumo/releases)），
> 官网 [lumo.xzji.top](https://lumo.xzji.top) 就是用 Lumo 自己搭的，每个新版本都跟着升级。
> 插件接口仍是实验性的（清单 `v1alpha1`），1.x 期间可能调整，变动会先写进更新记录。
> 项目还年轻、目前一人维护，上生产前请先在自己的环境里走一遍。

## 特性

- **内容**：文章与页面（状态机 / 置顶 / 可见性 / 修订历史）、树形分类、标签、评论（审核 / 反垃圾）、附件、菜单
- **双内容格式**：Markdown 与规范 HTML 一等公民（`rawType` 区分），块编辑器 TipTap v3 与 Markdown 编辑器 Milkdown 7
- **主题系统**：外置在 `themes/` 目录下，zip 上传即安装切换，`html/template` + layout/partial 约定
- **默认主题「墨 Ink」**：随包附带于 `themes/ink/`，为中文长文阅读设计；自托管思源宋体与 GSAP + Lenis 动效，无任何 CDN 依赖。首页由模块拼成，既有博客件（轮播 / 公告 / 分类 / 标签…）也有落地页件（主视觉 / 特性网格 / 图文展示 / 命令块），**同一个主题既能当博客也能当产品站**
- **认证与权限**：会话 Cookie + CSRF、PAT（scope 只能收窄，空 scope 无权限）、argon2id、自定义角色与所有权（`_any`）规则、登录限流
- **访客账户**：可选开放注册，邮箱验证 / 找回密码 / 账户页、收藏与「我的收藏」；表单全部原生提交，**关掉 JavaScript 也能用**
- **内容安全**：正文按权限净化（`content:unsafe_html` 默认仅管理员），评论一律转义后有限富化
- **附件**：本地 / S3 兼容存储、WebP 多档缩略图、EXIF 方向纠正、扩展名白名单 + 内容嗅探双向印证
- **全文搜索**：Go 侧二元组分词 + MySQL / MariaDB `FULLTEXT`，不依赖任何数据库插件或自定义配置
- **SEO**：`robots.txt` / `sitemap.xml` / `feed.xml` / `atom.xml` + canonical / OpenGraph / JSON-LD
- **插件系统**：zip 上传即装，能力逐项写进清单、**启用时列给站长确认**；后端是编译成 WebAssembly 的 Go 代码，跑在 [wazero](https://wazero.io) 沙箱里。订阅钩子、声明自己的数据、提供接口、往前台与后台加东西，插件之间可以声明依赖
- **安装与运维**：没配数据库时启动即进入浏览器安装向导；后台可查看、筛选、下载运行日志
- **在线升级**：后台「关于」页检查并安装新版本，校验 SHA-256、自检新二进制、备份旧版本后同步更新二进制与 `web/dist` 前端静态资源并自动重启（不覆盖 `themes/` 与 `plugins/`）
- **REST API**：Console / Public / Extension 三平面，OpenAPI 3.1 由 Go 代码生成，Console 的 TS 类型自动生成
- **模块化**：16 个功能模块以「编译期插件」形态组织，各自持有迁移与独立版本表

**路线图**：主题市场，以及把插件的接口稳定下来。见 [lumo.xzji.top/roadmap](https://lumo.xzji.top/roadmap)。

## 环境要求

| 项 | 版本 |
|---|---|
| Go | 1.26+ |
| Node.js | 24+ |
| MySQL / MariaDB | MySQL 8.0+ 或 MariaDB 10.6+ |

开发还需 [Task](https://taskfile.dev)：`go install github.com/go-task/task/v3/cmd/task@latest`

## 快速开始

```bash
git clone https://github.com/FeiBaiKin/Lumo.git
cd Lumo

# 全量构建：Console 前端 + 后端二进制
task all

# 配置数据库（口令只走环境变量，不写入配置文件）
export LUMO_DATABASE_DSN="mysql://user:password@127.0.0.1:3306/lumo?tls=false"

# 启动（首次启动自动执行迁移）
./lumo serve

# 创建初始管理员（需在交互式终端运行，密码不回显）
./lumo admin create-user -username admin -email admin@example.com -role super-admin
```

访问 http://127.0.0.1:8080 —— 根路径由主题渲染的访客前台接管，后台在 `/console/`。

手边还没有数据库时，可以跳过上面那行 `export` 直接 `./lumo serve`：程序会进入
**安装向导**，在浏览器里填完连接信息、站点名与管理员账号就装好了（见下一节）。

其余配置项可复制 `config.example.yaml` 为 `config.yaml` 后修改，
或用 `LUMO_*` 环境变量覆盖；优先级为 默认值 < 配置文件 < 环境变量 < 命令行参数。

## 部署到 Linux 服务器

发布包是单个静态二进制，目标机器上不需要 Go、Node 或 Docker。
从 [Releases](https://github.com/FeiBaiKin/Lumo/releases) 下载对应平台的包：

```bash
mkdir lumo && cd lumo
tar -xzf ../lumo_<版本>_linux_amd64.tar.gz   # 解出 lumo、web/dist、themes/ink、LICENSE、README.md
./lumo serve
```

首次启动会打印一条日志给出向导地址（默认 `http://127.0.0.1:8080/console/install`），
在浏览器里走完四步即可：数据库连接 → 站点信息 → 管理员账号 → 执行安装。
「测试连接」会回报目标库真实的版本、编码与已有用户数；数据库里若已有 Lumo 站点，
它会明确告诉你这是在**接管**而不是新建。

装完服务会自己重启进入正常模式并永久关闭向导（再次调用安装接口返回 409），
**不需要手动重启进程**。`data/` 下的上传、缓存、日志等目录与 `themes/`、`plugins/` 在启动时自动确保就绪。

数据库连接串保存在 `data/install.json`（权限 `0600`，含口令），**备份时请连
`data/` 一起备份**。

凭据要由编排系统统管时（systemd、Kubernetes、Ansible 等），预先设好
`LUMO_DATABASE_DSN` 再启动就能跳过向导 —— 它的优先级高于向导写入的值；
这种情形下用 `lumo admin create-user -username … -email … -role super-admin`
创建第一个管理员（口令从终端读取，需要 TTY）。

## Docker 部署

`deploy/` 下是整套部署文件：多阶段构建的 `Dockerfile`、含 MariaDB 11 LTS 的
`docker-compose.yml`，以及环境变量样板 `.env.example`。

```bash
cd deploy
cp .env.example .env          # 至少要填 MARIADB_PASSWORD 与 MARIADB_ROOT_PASSWORD
docker compose up -d

# 创建初始管理员。必须带 -it：口令从终端读取且不回显，没有 TTY 时命令会直接失败
docker compose exec -it lumo /lumo admin create-user -username admin -email you@example.com -role super-admin
```

随后访问 http://127.0.0.1:8080 ，后台在 `/console/`。
镜像为 `ghcr.io/feibaikin/lumo`（linux/amd64 与 linux/arm64 多架构清单）；
想从源码构建，加 `--build` 即可。

几个**刻意如此**的默认值：

| 默认 | 为什么 |
|---|---|
| 端口只绑 `127.0.0.1:8080` | TLS 交给前面的反向代理；要直接对外，改 `.env` 里的 `LUMO_BIND` |
| MariaDB 不映射端口 | 它只需被同一 compose 网络内的应用访问 |
| `MARIADB_PASSWORD` 无默认值 | 没填就让 compose 当场报错，而不是用弱口令把库跑起来 |
| `LUMO_SECURE_COOKIES=false` | 纯 HTTP 下开它会让登录「成功后立刻失效」；**上了 HTTPS 必须改成 true** |
| `LUMO_TRUSTED_PROXIES` 为空 | 不采信任何 `X-Forwarded-For`，避免客户端伪造来源 IP |

**数据分两处**：应用文件（上传、主题、插件）在 `lumodata` 卷（容器内 `/data`），
数据库在 `dbdata` 卷。删容器不丢，删卷才丢。

**数据库口令含特殊字符（`@ : / ? # %` 等）时要分开填两个变量**：`MARIADB_PASSWORD` 保持
原始口令，`LUMO_DATABASE_DSN` 单独填**只对口令段做百分号编码**的完整 URL——
把编码后的串填进 `MARIADB_PASSWORD` 会让首次部署必然失败，`deploy/.env.example` 有对照示例。

运行镜像是 distroless，**没有 shell**：排障靠 `docker compose logs`；容器内无法做 HEALTHCHECK，
探活从外部请求 `/healthz`（进程存活）或 `/readyz`（额外探测数据库，可用于负载均衡摘流）。

本机没装 Docker 时，可在 GitHub **Actions → Release → Run workflow** 保持 `snapshot` 打开
验证镜像构建（跑完整多架构构建但不推 GHCR）：`gh workflow run release.yml -f snapshot=true`。

## 备份与恢复

数据库、应用卷、`deploy/.env` **三样都要备**（密钥只存在于 `.env`，库和卷里都没有；
`.env` 已被 `.gitignore` 排除，必须单独备份）。`/data/backups` 只是应用建的空目录，
应用不会往里写东西。以下命令都在 `deploy/` 下执行。

```bash
# 数据库逻辑备份（-T 关掉 TTY 才能重定向到宿主机文件）
docker compose exec -T mariadb sh -c 'mariadb-dump -u"$MARIADB_USER" -p"$MARIADB_PASSWORD" --single-transaction "$MARIADB_DATABASE"' \
  > lumo-db-$(date +%Y%m%d-%H%M%S).sql

# 应用文件（uploads / themes / plugins 就是需要备份的全部内容；distroless 没有 tar，借 alpine）
docker run --rm -v lumo_lumodata:/data:ro -v "$PWD":/backup alpine:3 \
  tar czf /backup/lumodata-$(date +%Y%m%d-%H%M%S).tar.gz -C /data uploads themes plugins
```

库与上传文件分属两处存储，要让两者落在同一时点，先 `docker compose stop lumo` 再做整套备份。

**恢复**（先停应用）：删库重建以确保清掉旧表——

```bash
docker compose exec -T mariadb sh -c 'mariadb -u root -p"$MARIADB_ROOT_PASSWORD" -e "DROP DATABASE IF EXISTS \`$MARIADB_DATABASE\`; CREATE DATABASE \`$MARIADB_DATABASE\` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"'
docker compose exec -T mariadb sh -c 'mariadb -u"$MARIADB_USER" -p"$MARIADB_PASSWORD" "$MARIADB_DATABASE"' < lumo-db.sql
# 卷：清掉旧内容解开归档后，必须把属主改回 nonroot(65532)，否则文件写不进去
docker run --rm -v lumo_lumodata:/data -v "$PWD":/backup alpine:3 \
  sh -c 'rm -rf /data/uploads /data/themes /data/plugins && tar xzf /backup/lumodata-*.tar.gz -C /data && chown -R 65532:65532 /data/uploads /data/themes /data/plugins'
docker compose start lumo
```

dump 里有口令哈希与会话 / 令牌哈希，按密钥对待：不要放公开目录，传输与长期保存要加密。

**附件在 S3 时**：上传文件都在对象存储里，只备卷等于没备附件——给桶开版本控制设足够保留期，
或定期 `aws s3 sync s3://<桶>/<前缀> ./s3-backup/` 导出。恢复时桶内容必须与数据库 dump 对应同一时点。

**升级与回滚**：先把 compose 里的 `image:` 钉到具体版本或摘要，备份三样后
`docker compose pull lumo && docker compose up -d lumo`。
新版本还没跑过迁移时，换回旧镜像即可回滚；**迁移只向前**——一旦跑了迁移，
必须恢复升级前的数据库 dump 与卷归档，再切回旧镜像（顺序：停 → 换镜像 → 恢复库 → 恢复卷 → 起）。

**恢复后检查**：`/healthz` 与 `/readyz` 200、日志无迁移报错；原账号能登录；
抽一篇已发布文章前台渲染正常；附件可访问、媒体库能列出；评论正常显示。

## 在线升级

后台「系统 → 关于」页可以检查并安装新版本，发布包取自 GitHub Releases。

一次升级按顺序做五件事，任何一步失败都不会动到正在运行的程序：

1. 下载当前平台的发布包，**按 GitHub 接口给出的 SHA-256 核对**（老版本没有这个字段时按 `checksums.txt`），对不上直接中止
2. 从包里取出主程序，解到程序所在目录的临时文件
3. **跑一次 `lumo version -json` 自检**——确认它在这台机器上能运行，且确实是要装的那个版本
4. 把当前二进制复制一份到 `dataDir/backups`，再原地替换
5. 优雅停机后以新版本重启；数据库结构由新版本启动时自动迁移

自检这一步挡住的是「架构拿错、文件被杀软掏空、包里装错版本」这类问题——
没有它，一次坏掉的升级会让站点直接起不来，而那时后台已经打不开了。

检查新版本要连 `api.github.com`。下载时先测速：几个加速地址和 GitHub 直连各下开头 256 KB，
从最快的那个分 4 条连接下载，断了从断点接着下；这个来源失败或内容和摘要对不上，就换下一个。
内置的加速地址是几个公共的 GitHub 下载加速服务，后台「关于」页可以改成自己的，或者全删掉只直连。
这些地址改不了安装包：摘要取自 GitHub 接口，下完对不上就不装。访问 GitHub 要走代理时，
给进程设上 `HTTPS_PROXY`，检查与下载都会走它。

旧版本备份留在 `dataDir/backups`，默认保留最近 3 份（`update.keepBackups`），
后台可以逐份删除。要回退到某一份，把它复制回程序目录覆盖即可。

由发行方统一升级的部署可以整块关掉：`update.enabled: false`（或 `LUMO_UPDATE_ENABLED=false`）。

### 按部署形态怎么升级

能不能就地升级，取决于**换掉的那份二进制会不会消失**。程序启动时自己判断：
看它归哪个挂载点管——落在宿主机挂进来的目录或卷上就是持久的，落在容器自己的
根文件系统（overlay）上就不是。判断结果与理由都写在「关于」页上。

| 部署形态 | 后台一键升级 | 说明 |
|---|---|---|
| 二进制 + systemd | ✅ | `syscall.Exec` 换进程镜像，**PID 不变**，systemd 不会把它看成一次崩溃重启 |
| 二进制 + supervisor / 裸跑 / screen | ✅ | 同上，守护进程察觉不到发生过重启 |
| **1Panel「运行环境」、宝塔「Go 项目管理器」** | ✅ | 这些**是容器**，但站点目录从宿主机挂进来，二进制躺在宿主机磁盘上——容器重建它一根汗毛不少 |
| LXC / OpenVZ 虚拟化的 VPS | ✅ | 「系统容器」，跑的是直接部署的二进制，与普通机器无异 |
| 官方 Docker 镜像 / compose / K8s | ⚠️ 默认拒绝 | 二进制打在镜像层里，见下 |
| 程序目录只读 | ❌ | 交给部署脚本或包管理器 |

K8s 建议直接关掉（`update.enabled: false`）：升级本就归编排管，多副本时一个 Pod
升了其他没升更是麻烦。

### 二进制打在镜像里时怎么办

这种情况下就地替换是白费功夫：换掉的文件活在容器的可写层，**重建**容器
（改配置、拉新镜像、`compose up --force-recreate`）就回到镜像里的版本。
后台会直接给出该换成哪个标签、以及怎么换。三条路各有取舍：

1. **手动换标签**（最稳）：把镜像改成 `ghcr.io/feibaikin/lumo:<新版本>` 后重建容器。
   1Panel 在「容器 → 编辑 → 镜像」，宝塔在 Docker 模块的容器编辑里；命令行是
   `docker compose pull && docker compose up -d`（compose 里用 `:latest` 时）。
   数据都在卷上，重建不丢。
2. **自动拉新镜像**：给容器装一个 Watchtower（1Panel 应用商店里有），它定时检查
   镜像更新并自动重建容器。这是容器世界里「自动升级」的标准做法，Lumo 这边不需要
   任何配置——发布正式版时 `:latest` 会跟着动。
3. **开 `update.allowInContainer`**：之后就能在后台一键升级，不必再碰镜像标签。
   代价写清楚：**重建容器时会退回镜像里的版本**。为此程序会把「由在线升级装到了哪个
   版本」记在 `dataDir/update-state.json`（那是挂载卷，活得比容器长），下次启动发现
   版本变旧就在日志里记一条 warn、在后台「关于」页明说，不会无声无息地退回去。
   这个开关只对这一种情形有效：它推翻不了「目录只读」，那是物理事实不是策略。

> 注意「在容器里」与「二进制会消失」不是一回事。面板类部署（1Panel 运行环境、
> 宝塔 Go 项目管理器）都是容器，但程序文件在宿主机目录上，属于上面表里的 ✅ 那一档，
> 不需要任何开关。

## 后台 Console

React SPA（`/console/`），侧栏七组导航：仪表盘 / 内容 / 媒体 / 外观 / 用户 / 设置 / 系统，
另有个人中心（资料、改密码、访问令牌）。块编辑器（TipTap v3）与 Markdown 编辑器（Milkdown 7，
语法集与服务端 goldmark + GFM 对齐）产出同一对字段；站点设置与主题设置共用同一套通用表单引擎
（JSON Schema 子集 + `x-widget`，18 种控件）；命令面板 Ctrl/⌘ K；明暗双主题默认跟随系统。
权限只决定入口显示与否，真正的拦截始终在服务端。

前端未构建时后端仍可启动，`/console/` 返回构建提示，不影响 API 开发。

## 主题

> 要写主题请直接看 **[主题开发文档](./docs/theme-development.md)**：
> 上下文字段、Finder、模板函数、设置声明与打包安装的完整参考。
> 本节只是概览。

主题是一个 zip 包，后台「外观 → 主题」上传即切换：

```
<theme>/
├── theme.yaml          # 元信息：name / label / version / author / requireLumo
├── settings.yaml       # 设置项声明（可选），与站点设置同一套表单 Schema
├── templates/          # layouts/ 与 partials/
├── static/             # 静态资源，经 /theme-assets/<主题名>/ 访问
└── cover.webp          # 可选，后台主题页的特色图（也可以是 png、jpg；4:3，建议 1200×900）
```

**必需模板只有四个**：`index.html`、`post.html`、`page.html`、`404.html`。另有十二个可选模板
（全部文章列表，分类 / 标签 / 归档 / 搜索 / 作者，登录 / 注册 / 找回密码 / 重置密码 / 账户页，
以及我的收藏），缺省时**整页回退**到内置主题「墨 Ink」，不会报错或渲染空白。
模板可用数据：路由上下文（`.Site` / `.Post` / `.Posts` / `.Pagination` / `.Theme.Settings` 等）
与只读 Finder 函数（`{{ .Find.Posts.Recent 5 }}`、`.Find.Categories.Tree`、`.Find.Menus.Get "primary"` 等）。

前台路由约定：全部文章列表 `/posts`、文章 `/posts/<slug>`、独立页面 `/<slug>`、
分类 `/categories/<slug>`、标签 `/tags/<slug>`、归档 `/archives/<年>[/<月>]`、
作者 `/authors/<用户名>`、搜索 `/search?q=`；账户相关为 `/login`、`/register`、
`/forgot-password`、`/reset-password`、`/account`。
`/posts` 让位给同 slug 的独立页面——站内建了 slug 为 `posts` 的页面（配 `page-posts` 之类的专用
模板）时显示那个页面，列表页只在没有这个页面时接管，已有站点不会被新路由挤掉。
模板改动在后台点「重新加载」即可生效；开发时设 `LUMO_THEME_DEV=true` 自动重载、静态资源不缓存。

## 插件

> 要写插件请直接看 **[插件开发文档](./docs/plugin-development.md)**：
> 清单字段、SDK、钩子、自己的数据、宿主能力、接口与前台插槽的完整参考。
> 三个可运行的示例在 [`examples/plugins`](./examples/plugins)。本节只是概览。

插件是一个 zip 包，后台「插件」上传，启用后立即可用，不需要重启：

```
<plugin>/
├── plugin.yaml         # 清单：元信息、能力、钩子、接口、前台、资源、定时任务
├── plugin.wasm         # 后端代码（可选），用 Go SDK 编译成 wasip1 模块
├── settings.yaml       # 设置项声明（可选），与主题设置同一套表单 Schema
└── static/             # 静态资源，经 /plugin-assets/<插件名>/ 访问
```

插件分两种。**纯声明式**的只有清单、设置与静态文件；**带后端**的另有一段 Go 代码，
用 [`sdk/go`](./sdk/go) 编译成 WebAssembly，跑在 wazero 沙箱里（每个实例 32 MiB 内存、
一次调用 10 秒、连续出错 5 次自动停用）。声明的能力**启用时逐项列给站长确认**，
升级后多要了能力会先停用、等再次确认。

插件可以：

- 在文章发布 / 更新 / 删除、评论创建 / 通过、用户注册时**收到通知**（异步，不拖慢那次请求）
- **改写正文**、**判定评论**（同步过滤器，超时或出错就沿用原来的值）
- 声明**自己的数据**：键值存储，以及 JSON Schema 描述的资源——后台自动出列表页与编辑页
- 提供**自己的接口** `/api/v1/plugins/<插件>/<路径>`，公开的或限定权限串的
- 往**前台的五个插槽**（页头、页脚、正文前后、评论区下）与侧栏小组件里放东西，正文里支持短代码
- 在**后台加自己的页面**：隔离的 iframe，只能经宿主转发调用本插件自己的接口
- 声明对**其他插件**的依赖与版本范围

**主题要给插件留位置**：插槽要主题调 `{{ .Slot "footer" }}` 才会出现，
内置主题「墨」已经接好，见[主题开发文档](./docs/theme-development.md#给插件留位置)。

> 插件系统从 **0.2.0** 开始有；0.1.9 及更早的版本里插件是纯声明式的，不执行代码。

## REST API

三个平面，前缀与鉴权策略固定：

| 平面 | 路径 | 鉴权 |
|---|---|---|
| Console | `/api/v1/console/**` | 会话或 PAT，**默认强制认证** |
| Public | `/api/v1/public/**` | 匿名可读已发布内容、发表评论；收藏需登录 |
| Extension | `/apis/{group}/{version}/{资源段}` | 强制认证，插件声明的自定义数据的通用 CRUD |

- 所有接口经 [huma](https://huma.rocks) 注册，OpenAPI 3.1 由代码生成：
  `/api/openapi.json`（另有 3.0 降级版）与交互式文档 `/api/docs`
- 错误一律为 RFC 9457 `application/problem+json`；校验失败 422 逐条列 `errors`；请求体未知字段拒绝
- 列表统一 offset 分页：`page` / `size`（默认 20、上限 100），响应 `items` / `page` / `size` / `total`
- 根路径另有四份非 JSON 文档：`/robots.txt`、`/sitemap.xml`、`/feed.xml`（RSS 2.0）、`/atom.xml`（Atom 1.0）
- Console 的 TS 类型由规范生成、不手写：`task web:api` 导出规范并生成 `schema.d.ts`
  （规范与生成物都进版本库，前端构建不依赖后端在跑）

## 认证与安全

- **会话**：HttpOnly Cookie（`SameSite=Lax`）+ CSRF 双提交校验；库中只存会话与令牌的 SHA-256
- **PAT**：`Authorization: Bearer lumo_pat_...`，明文只在创建时返回一次；scope 与用户权限取交集，
  只能收窄；签发需会话 + 重新输入密码，令牌不能签发令牌；**空 scope 表示没有任何权限**
- **正文按权限净化**：没有 `content:unsafe_html`（默认仅 admin / super-admin）的角色，
  正文在保存时按允许列表净化（保留排版、表格、代码块、远程 iframe，去掉脚本与事件属性）；
  原稿 `raw` 不净化。把该权限授予 editor 等于允许其可对管理员执行脚本
- **登录限流**：失败按账号（15 分钟 8 次）与 IP（15 分钟 40 次）计数 → 429；argon2 校验受进程级
  并发闸门约束 → 503
- **凭据失效联动**：改密码 / 重置口令 / 停用账号立即清除该用户全部会话与令牌
- **上传安全**：类型由扩展名白名单与内容嗅探双向印证，客户端 `Content-Type` 一概不采信；
  文件名随机化；本地附件经带 `nosniff` 与 sandbox CSP 的静态路由提供
- **评论**：匿名访客的唯一写入面，一律先全文转义再做有限富化；邮箱 / IP / UA 不进前台响应

生产环境务必设置 `LUMO_SECURE_COOKIES=true`（HTTPS）与 `LUMO_TRUSTED_PROXIES`（可信反代 CIDR）。
**数据库 DSN 只走环境变量 `LUMO_DATABASE_DSN`**，不进配置文件。
SMTP 口令与 S3 访问密钥在后台「设置 → 邮件发送 / 附件存储」里填，**加密入库**
（AES-256-GCM，主密钥是 `data/secret.key`，可用 `LUMO_SECRET_KEY` 指定），接口不回传明文。
**备份必须连 `data/` 一起备份**：只恢复数据库，库里那些口令解不开。
`LUMO_SMTP_PASSWORD` / `LUMO_S3_ACCESS_KEY` / `LUMO_S3_SECRET_KEY` 保留为兜底，后台没填时生效。

## 配置

完整示例见 `config.example.yaml`，主要分组：

- `server` — 监听地址、对外地址、超时、可信代理、Secure Cookie、请求体上限
- `database` — 连接池与启动时自动迁移（`--no-migrate` 可关）
- `log` — 级别、格式（text / json）、是否同时写文件与日志的保留天数
- `update` — 在线升级：总开关、自动检查间隔、更新源仓库、备份保留份数
- `webDir` / `themesDir` / `pluginsDir` — 外置前端静态产物（默认 `./web/dist`）、主题（`./themes`）与插件（`./plugins`）目录
- `dataDir` — 运行时数据目录（`uploads` / `cache` / `logs` / `backups`）

日志默认**同时写控制台与文件**：控制台那一路保持 `log.format` 指定的格式，
供 `docker logs` 与 `journalctl` 使用；文件那一路一律 JSON，按天切割写入
`dataDir/logs`，默认保留 14 天，后台「系统 → 日志」读的就是它。
不想落盘时设 `log.file: false`（或 `LUMO_LOG_FILE=false`），控制台输出不受影响。

普通请求（默认 10 MiB）与 multipart 上传（默认 64 MiB）是**两条独立上限**，按内容类型区分。
附件存储在后台「设置 → 附件存储」切换本地或 S3，密钥在同一页上填。

## 开发

```bash
task                   # 列出所有任务
task all               # 全量构建（前端 web/dist + 后端二进制）
task run -- serve      # 直接运行后端
task web:dev           # 前端开发服务器（HMR，代理到 :8080）
task test              # Go 测试（集成测试需 LUMO_TEST_DSN）
task check             # 提交前自检：格式化 + vet + lint + 测试
task web:lint          # Biome + tsc --noEmit
task web:api           # 重新导出 OpenAPI 规范并生成 TS 类型
```

前端（`web/`）技术栈为 Vite 6 + React 19 + TS strict + Tailwind v4 + Radix UI + TanStack Query，构建输出至 `web/dist`（运行期由服务端直接从磁盘读取）。

**测试**只守最容易出事、又最难靠人工走查发现的地方：正文净化、评论转义、访问令牌与权限、
zip 安全解压、升级前的校验和与挂载判定，以及按 `serve` 同一条装配路径搭起整站的关键流程。
集成测试连 `LUMO_TEST_DSN` 指向的库，库名必须含 `test`，否则直接失败；
每个测试建一个临时 schema，跑完即删。没设这个变量时集成测试自动跳过，单元测试照跑。

**模块化**：功能模块实现 `app.Module` 及可选能力接口（迁移 / 设置 / 权限 / 钩子 / 路由），
在 `cmd/lumo/modules.go` 登记——这是核心与模块间**唯一装配点，顺序即依赖顺序**。
`Register` 只做装配、不得访问数据库；`serve` 顺序固定为：装配 → 迁移 → 播种 → Start → 服务 → 逆序 Close。
每个模块自带迁移（`migrations/*.sql` 经 go:embed），版本表为 `goose_db_version_<模块>`，
迁移编号只需在模块内递增。

全链路固定 `-tags nodynamic`（产物不依赖系统 libwebp），时区内嵌 `time/tzdata`。
发布产物为六个平台的单一静态二进制（linux / windows / darwin × amd64 / arm64，`CGO_ENABLED=0`），
配置见 `.goreleaser.yaml`；推 `v*` 标签即触发 Release（归档、校验和、GHCR 多架构镜像）。

## 命令

```
lumo serve       启动 HTTP 服务（-addr -config -no-migrate -debug-sql）
lumo migrate     管理数据库迁移：
                   up（缺省） | status | version | down [来源]（仅开发排错）
lumo openapi     导出 OpenAPI 规范（-o 写文件，-3.0 出降级版本）
lumo admin       管理用户：
                   create-user | reset-password | list-users
lumo version     输出版本信息
```

`admin` 的密码一律从终端读取（不回显、不进 shell 历史），需在交互式终端中运行。

## 项目结构

```
cmd/lumo/          CLI 入口与模块装配（modules.go 是唯一装配点）
internal/
  app/             Module 契约、App 注册器、核心权限声明
  api/             huma 三平面装配、错误桥接、分页约定
  auth/            用户、角色、会话、令牌；认证与管理端点
  account/         访客侧账户：注册 / 邮箱验证 / 找回密码 / 账户页（原生表单，不依赖 JS）
  install/         首次安装向导：没有数据库连接时接管启动，装完写入 data/install.json 后自动重启
  secret/          凭据加密保管（AES-256-GCM），口令类设置加密入库后接口不回传明文
  config/ database/ migrate/ logging/ httpx/ server/ workdir/ version/ slug/
  console/         管理后台 SPA 静态资源磁盘服务与路由回退
  media/ taxonomy/ content/ settings/ comment/ favorite/ mail/ menu/ seo/   功能模块
  plugin/          插件系统：包格式与生命周期、wazero 运行时、钩子分发、接口与前台插槽、依赖
  pkgzip/          主题与插件共用的 zip 安全解压
  logs/            后台日志页的读取端：从 dataDir/logs 的 JSON 行里查询、下载
  update/          在线升级：查 GitHub Releases、校验下载、备份替换二进制与 web/dist 并自重启
  form/            声明式表单 DSL：设置分组的 Go 侧声明与 settings.yaml 反解
  extension/       Extension 平面的通用 CRUD：插件声明的自定义数据模型
  search/          全文搜索：Go 侧二元组分词 + FULLTEXT 索引与后台对账
  theme/           主题系统：模板引擎、外部主题包加载、前台路由、主题设置
migrations/        核心 goose SQL 迁移
web/               Vite + React + TypeScript 后台前端（构建产物在 web/dist/）
  openapi/         导出的 OpenAPI 规范（生成物，进库）
  src/api/         从规范生成的类型与 openapi-fetch 客户端
  src/components/  UI 原语、实体列表系统、表单引擎、两个编辑器、应用外壳
  src/pages/       七组导航对应的页面
  src/styles/      三层设计 token（primitive → semantic → component）
themes/            外置主题目录（含默认附带主题 themes/ink/）
plugins/           外置插件目录
sdk/go/            插件 SDK（独立模块），插件作者用它编译 WebAssembly 后端
examples/plugins/  三个示例插件的源码（独立模块），build.sh 编 wasip1 包并打 zip
deploy/            Dockerfile（源码构建）、Dockerfile.goreleaser（发布装箱）
                   docker-compose.yml、.env.example
docs/              贡献指南、许可相关条款、主题开发与插件开发文档
```

## 参与贡献

开发环境、代码约定与提交规范见 [CONTRIBUTING.md](./docs/CONTRIBUTING.md)；
参与前请先读一遍[行为准则](./docs/CODE_OF_CONDUCT.md)。

项目采用开源 + 商业双授权，提交代码前需要签署 [CLA](./docs/CLA.md)——
你保留自己代码的版权，授予的是许可而非所有权。

发现安全问题请走 [SECURITY.md](./docs/SECURITY.md) 里的私有报告通道，不要开公开 Issue。

## 赞赏

如果 Lumo 对你有用，可以扫码赞赏，支持项目继续做下去。

<table>
  <tr>
    <td align="center"><img src="./docs/images/sponsor-wechat.jpg" height="280" alt="微信赞赏码"><br>微信</td>
    <td align="center"><img src="./docs/images/sponsor-alipay.jpg" height="280" alt="支付宝收款码"><br>支付宝</td>
  </tr>
</table>

## 许可证

[AGPL-3.0](./LICENSE)，并附带**[插件与主题接口例外条款](./docs/EXCEPTIONS.md)**：
通过主题模板接口或插件 API 与 Lumo 交互的独立作品不构成衍生作品，
可以用任何许可证发布，包括闭源出售。

**程序本体免费，怎么用都行**——个人站、公司站、商业媒体站、企业内部部署，
不收费、不分成、不需要额外授权。只有把 Lumo 本身作为托管服务转售、或嵌入闭源产品
分发，才需要[商业授权](./docs/COMMERCIAL.md)。

- 开发与出售主题、插件，以及规划中的主题市场：[THEMES.md](./docs/THEMES.md)
- 「Lumo」名称与标识的使用规则：[商标政策](./docs/TRADEMARK.md)
