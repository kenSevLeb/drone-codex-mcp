# Codex 安装说明

仅在用户要求安装或更新本项目时执行以下步骤。普通开发或排障请求不要触发安装。

1. 在项目根目录检查 `codex --version`。需要如实报告安装到当前用户的 Codex，避免 sudo。若 PATH 缺少 codex，先查本机 Codex 客户端自带 CLI。
2. Windows 仓库在 PowerShell 运行 `.\install.ps1`，独立 ZIP 解压后运行 `.\drone-mcp.exe install`。macOS 和 Linux 仓库运行 `sh install.sh`，自动识别平台并从 GitHub Releases 下载对应版本并校验。macOS 和 Linux 单独解压的可信发行包直接运行 `./drone-mcp install`。若下载失败，给出对应版本的 Releases 链接，勿自行安装 Go。
3. 安装器会注册全局 drone MCP，复制内置 Skill，并完成本地 STDIO 检查。遇到同名冲突先报告，不要删除现有配置。成功后用 `codex mcp get drone` 确认命令路径，提示新开会话。安装过程不要读取剪贴板、打印凭据或触发远端构建。个人 Token 仅在用户另行授权后配置，见 README。
