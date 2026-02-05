# BilibiliDanmuRobot-Core

本模块是 BDR 的核心逻辑（弹幕/礼物处理、配置、HTTP 调用等），并内嵌 `blivedm-go`。

## 文档入口

- `docs/README.md`

## 环境

- Go：以 `go.mod` 为准（当前是 Go 1.24）

## 本地测试（build tags）

Core 的测试工具是 build-tagged mains（在 `BilibiliDanmuRobot-Core/test/`）：

```bash
go -C BilibiliDanmuRobot-Core build -tags=localtest ./test
go -C BilibiliDanmuRobot-Core build -tags=localtest_entry ./test
```

注：`localtest_ai` tag 存在，但 AI 功能规划在 v2；v1 文档不以 AI 为主。

## 鸣谢

- https://github.com/Akegarasu/blivedm-go
