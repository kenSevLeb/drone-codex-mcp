# Drone MCP for Codex

在 Codex 里查看 Drone CI 构建、排查失败步骤、重跑任务，或将指定构建发布到目标环境。支持多个 Drone 实例，按项目的 Git Remote 记住对应的服务器。

**Windows · macOS · Linux**　支持 x64 和 ARM64，使用预编译包无需安装 Go。

[下载安装包](https://github.com/kenSevLeb/drone-codex-mcp/releases/latest) · [全部版本](https://github.com/kenSevLeb/drone-codex-mcp/releases)

## 快速开始

### 1. 安装到 Codex

准备好 Codex CLI 和 Git。克隆本仓库或下载并解压源码，用 Codex 打开包含 `AGENTS.md` 的目录，告诉它：

> 帮我安装这个项目到 Codex，并验证 MCP 是否可用。

也可以在项目根目录自行运行安装脚本。

| 系统 | 命令 | 单独下载发行包时 |
| --- | --- | --- |
| Windows PowerShell | `.\install.ps1` | 解压后运行 `.\drone-mcp.exe install` |
| macOS 或 Linux | `sh install.sh` | 解压后运行 `./drone-mcp install` |

安装脚本根据本机架构和 VERSION 从 GitHub Releases 下载安装包并校验 SHA-256。离线安装时可提前下载对应的压缩包和 .sha256 文件，放进源码根目录的 dist 文件夹。请从可信来源获取安装包。Windows 和 macOS 版本未经开发者签名，macOS 版本也未公证。若系统拦截，可在审阅源码后使用 Go 1.23 或更高版本运行 `go run . install`。

安装完成后运行 `codex mcp get drone` 检查注册状态。程序位于 `~/.drone-mcp/bin/`，配套 Skill 默认位于 `~/.codex/skills/drone/`。使用自定义 `CODEX_HOME` 时，Skill 会安装到对应目录。

### 2. 连接你的项目

安装后，在**你要构建的业务项目**中打开新的 Codex 会话，直接说：

> 帮我连接这个项目的 Drone。登录后请帮我点个人页的复制按钮，验证并保存到这台电脑，再查一下最近一次构建。不要发布。

1. **发一个链接。** 打开你平时看构建结果的网页，把浏览器地址栏里的链接发给 Codex。首页、某次构建的页面都可以。不要发带密码或密钥的链接。找不到时，可以从团队的构建通知进入。
2. **按提示登录。** Codex 会先保存地址，再打开个人中心。需要登录时，自己在网页里登录，回来告诉 Codex「已登录」。已经登录就不用重复操作。

浏览器支持操作且能确认复制成功时，Codex 会替你点击个人 Token 的复制按钮，将剪贴板里的凭据直接交给本机程序验证。**不需要把 Token 发给 Codex。** 复制会替换当前剪贴板内容，配置完请清空剪贴板。浏览器无法操作或页面没有复制按钮时，按下方的手动步骤完成。

看到「已连接」后核对账号和项目。如果中途关闭了会话，下次在原项目里说「继续配置 Drone」，Codex 会从保存的地址接着做。地址保存不代表登录成功。账号验证失败不会覆盖原凭据，仓库验证通过后才完成绑定。

地址和凭据保存在你自己的电脑上。同一实例下的多个项目共用一个账号。请使用可信的 Drone 地址，优先选 HTTPS，HTTP 会明文传输凭据。

### 以后怎么用

- 日常查询可说「查看当前项目最近一次构建失败的原因」。移动项目目录不会影响绑定。
- 更换实例可说「解除这个项目的 Drone 绑定，再引导我绑定到新的实例」。解绑会保留原实例的 Token。
- 绑定按 Git 主机、非标准端口和 `owner/repo` 匹配。常见 SSH、HTTPS 地址会去掉用户名、默认端口和末尾的 `.git`。非标准端口不同会视为不同来源。目前支持两段式仓库路径。

### 自动复制不可用时怎么办

1. 打开项目对应的 Drone 账号页。在你自己的 Drone 首页地址后加上 `/account`，例如 `https://ci.example.com/account`。
2. 如果跳转到登录页，用自己的账号完成登录和授权，然后返回 `/account`。
3. 找到 **Token** 或 **Personal Access Token**，只复制令牌值。如果页面显示的是 `export DRONE_TOKEN=...`，只复制等号后面的值，不含引号。
4. 回到 Codex，告诉它「我已复制这个 Drone 实例的 Token，请从剪贴板配置并验证账号」。**不要把 Token 粘贴到聊天里。**

需要认证时，Codex 也会尝试用默认浏览器打开账号页。安装时不会打开账号页或读取剪贴板。

### 手动保存 Token（可选）

如果想自己保存，确认剪贴板中只有 Token，并将命令中的地址换成获取 Token 的 Drone 实例地址，去掉 `/account`。macOS 用户可在终端执行以下命令。

```sh
pbpaste | "$HOME/.drone-mcp/bin/drone-mcp" configure https://ci.example.com
```

Windows 用户可以在 PowerShell 使用以下命令。

```powershell
Get-Clipboard -Raw | & "$HOME\.drone-mcp\bin\drone-mcp.exe" configure https://ci.example.com
```

Linux 用户在 Wayland 下可用 `wl-paste`、X11 下可用 `xclip -selection clipboard -o` 替换 macOS 命令中的 `pbpaste`。手动保存后，请 Codex「验证账号并绑定当前 Git 项目」。

该命令从标准输入读取 Token，原子更新 ~/.drone-mcp/config.yaml，macOS 和 Linux 权限为 0600，Windows 写入时设置当前用户专属 ACL。其他实例重复执行并换成对应地址。每个地址保存一个账号，重复配置会替换该地址的 Token。这里的手动 configure 只保存，不联网验证。Codex 自动导入使用 configure-verified，先向已经保存的实例验证账号，成功后才写入。之后清空剪贴板，再调用 drone_whoami 核对身份。文件为明文，请勿提交或分享。HTTP 会明文传输凭据，建议使用 HTTPS。

源码仓库提供 config.example.yaml 示例。支持 HTTP(S) 根地址及端口，不支持子路径。每次调用重新加载。缺少凭据或服务器返回 401 时工具报告 AUTH_REQUIRED 和 account_url。禁止跟随重定向。若写配置时进程异常退出，确认没有其他 configure 在运行再清理残留的 config.yaml.lock。

## 升级和卸载

拉取新版后重新执行安装脚本即可升级，已保存的实例和项目绑定会保留。Windows 如果提示文件占用，请先关闭使用该服务的会话。安装器发现其他同名服务或 Skill 时会停止，避免覆盖。

卸载时先执行 `codex mcp remove drone`，然后移除安装器创建的 Skill 目录与程序。若不再使用，另行删除个人配置并在 Drone 账号页撤销相应凭据。移除 MCP 注册不会自动清除 Token。

## 17 个 MCP 工具

除列出实例、解析本地 YAML、解析项目和解绑项目外，其他工具都需要 server。仓库参数 repo 格式为 owner/repo，build、stage、step 都使用 number。

| 工具 | 其他参数 |
| --- | --- |
| drone_resolve_project | remote，已绑定且有凭据时验证身份 |
| drone_bind_project | remote，可选 repo，验证后保存到本机 |
| drone_unbind_project | remote，只删除项目绑定 |
| drone_save_server | 用户提供的首页或构建链接，可选 remote，立即保存地址，不联网 |
| drone_list_servers | 无 |
| drone_whoami | 无 |
| drone_list_repos | page、per_page 可选 |
| drone_get_repo | repo |
| drone_list_builds | repo，分页可选 |
| drone_get_build | repo、build |
| drone_get_logs | repo、build、stage、step，可选 tail，默认 200 条 |
| drone_wait_build | repo、build，可选 timeout_seconds，默认 30，最多 45 |
| drone_list_targets | path 为本地 .drone.yml 或 .drone.yaml 的绝对路径 |
| drone_create_build | repo、branch，可选 commit |
| drone_restart_build | repo、build |
| drone_stop_build | repo、build |
| drone_promote | repo、build、target |

最后四项会改变远端状态。授权范围由操作者和 Codex 控制，服务端使用该 Token 的实际权限，没有独立审批机制。写请求超时后先查构建历史。日志先读取再截取，单次响应上限 16 MiB。常见凭据已做脱敏，仍须注意业务日志中的其他敏感信息。

例如可以让 Codex “查当前项目最近一次构建的失败步骤，只读，不发布”。静态目标来自本地 YAML 的 trigger.target 和 steps[].when.target，需结合远端提交、事件和条件判断。Tag 由 Git 推送触发，MCP 不推送代码。

## 开发与测试

`go test -race ./...` 在本机模拟 Drone API，通过 MCP 客户端验证工具调用，不需要真实 Token。

## 给维护者

使用 Go 1.23+。开发时用 `go run . install` 安装当前源码。更新 VERSION 后推送同名版本标签（例如 v0.3.0）。发布工作流执行测试并上传六个平台的安装包和 SHA-256 校验文件，构建产物不进入 Git 历史。本机打包可运行 `sh scripts/release.sh`，再用 `sh scripts/test-install.sh` 做隔离安装测试。

### 隐私和反馈

配置文件含有明文凭据，请留在用户目录。提交问题时只提供操作系统、程序版本、复现步骤和已脱敏的错误信息。不要上传个人配置、完整构建日志、账号页截图或私有仓库地址。第三方依赖的许可文本见 `THIRD_PARTY_NOTICES.txt`。
