# DeepSeek Harness Desktop

为 [DeepSeek Harness](https://www.deepseek.com/harness/) 提供的桌面外壳：检测 Node.js，启动 `npx @deepseek-ai/dsh web`，并在窗口中打开 `http://127.0.0.1:3080`。

## 要求

- Go 1.25+
- 运行时需要 Node.js `^22.19.0` 或 `>=24`（应用内可一键安装到用户目录）

## 开发

```sh
make wails
```

没有 Node / npm 时，启动页会提示安装；安装完成后自动执行 `npx -y @deepseek-ai/dsh web`。npm 缓存在应用数据目录，之后启动不必重新下载。

## 打包

```sh
make macos      # bin/DSH.app
make windows    # bin/DSH-installer.exe（需 wails3 + makensis）
```

安装包不内置 `@deepseek-ai/dsh`。Node 就绪后由 npx 下载。

若本机 Homebrew `makensis` 3.11 崩溃，仍可使用 `bin/DSH-amd64.exe` / `bin/DSH-arm64.exe` 便携版。

数据目录：

- macOS: `~/Library/Application Support/DSH Desktop`
- Windows: `%APPDATA%\DSH Desktop`
