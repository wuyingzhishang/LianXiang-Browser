# Windows 发布

本地运行 `bat\publish.ps1 -Target WINDOWS -WindowsFormat BOTH`。版本默认读取 wails.json，可用 `-Version` 指定。完整 Windows 本地构建默认写入 `publish/output/v<版本>/`，包括独立 EXE、NSIS 安装包、便携 ZIP 和这批产物的 SHA256SUMS.txt。可用 `-OutputDirectory` 选择 publish/output 内的目录。开发用可执行文件位于 build/bin。

推送产品变更到 main 后，GitHub Actions 检查 Go 和前端、运行打包测试，按上一个正式版本递增补丁号。Windows 作业从同一提交独立构建四个附件，发布作业验证草稿附件的名称、数量、大小及 SHA-256 后才公开。文档更新单独推送时跳过发版。

发布前把简介写入根目录的 RELEASE-NOTES-v<版本>.md 并随功能一起提交。工作流优先使用该版本的专用文档，找不到时调用 GitHub 自动生成说明。公开后的下载入口为 [GitHub Releases](https://github.com/wuyingzhishang/LianXiang-Browser/releases)。

本地构建和 GitHub 构建分别使用各自生成的校验清单。若需与 GitHub 完全相同的字节，下载同一 Release 的全部四个附件，并用该 Release 的校验清单核对。
