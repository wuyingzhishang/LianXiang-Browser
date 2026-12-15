# Windows 发布

本地运行 `bat\publish.ps1 -Target WINDOWS -WindowsFormat BOTH`。版本默认读取 wails.json，可用 `-Version` 指定。完整 Windows 本地构建默认写入 `publish/output/v<版本>/`，包括独立 EXE、NSIS 安装包、便携 ZIP 和这批产物的 SHA256SUMS.txt。可用 `-OutputDirectory` 选择 publish/output 内的目录。开发用可执行文件位于 build/bin。

推送产品变更到 main 后，GitHub Actions 检查 Go 和前端、运行打包测试，按上一个正式版本递增补丁号。Windows 作业从同一提交构建三个程序包及 `SHA256SUMS.txt`。发布作业核对这四个文件后，按正式标签、安装包大小和 SHA-256 生成第五个附件 `latest.json`。工作流会验证草稿中全部五个附件的名称、数量、大小及 SHA-256，然后公开发布。文档更新单独推送时跳过发版。

发布前把简介写入根目录的 RELEASE-NOTES-v<版本>.md 并随功能一起提交。工作流优先使用该版本的专用文档，找不到时调用 GitHub 自动生成说明。公开后的下载入口为 [GitHub Releases](https://github.com/wuyingzhishang/LianXiang-Browser/releases)。

本地构建和 GitHub 构建分别使用各自生成的校验清单。若需与 GitHub 完全相同的字节，下载同一 Release 的程序包及 `SHA256SUMS.txt`，按文件名核对。`latest.json` 供客户端检查更新使用，无需手动下载。

## 应用内更新

Windows x64 安装版启动后每小时检查一次，也可在「系统设置 → 软件更新」手动检查。客户端优先读取 `releases/latest/download/latest.json`，旧版本没有清单或清单不可用时查询 GitHub Releases API。两条路径都仅接受本仓库稳定版的指定安装包，且需要文件大小和 SHA-256。便携版可从发布页下载。

用户确认安装后，客户端重新检查版本，下载并校验安装包，关闭应用及受管理的浏览器。更新助手在申请 Windows 安装授权前再次校验文件，安装后重启应用。此流程独立于用户设置的主窗口关闭偏好。
