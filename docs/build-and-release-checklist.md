# Windows 发布检查清单

- 核对版本元数据、Release 简介和目标提交。
- 运行 Go 与前端测试、生产构建及打包检查。
- 核对三个 Windows 产物的版本、SHA-256 和包内配置，确认包内没有用户数据。
- 在本地与 GitHub 各自的发布目录使用同批校验清单。
- 核对发布作业生成的 `latest.json` 与同一标签的安装包名称、下载路径、字节数及 SHA-256 一致。验证上一个安装版能检查到新版本，取消后不会下载。

## 更换推荐内核时验证实例隔离

在 Windows PowerShell 中将 `$env:LIANXIANG_AUDIT_BROWSER` 设为待发布内核的可执行文件绝对路径，然后执行 `go test ./backend -run '^TestBrowserProfileStorageIsolation$' -count=1 -v`。记录内核来源、文件版本、SHA-256 和测试结果。检查使用临时实例及本机测试站点，验证 Cookie、Local Storage、IndexedDB、Cache Storage、Service Worker 和 OPFS 的隔离、重启和清理缓存后的持久性，并用合成 Cookie 导出实例包。未指定内核时该用例会跳过。
