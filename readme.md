# 弹幕机器人核心部分
- 环境：go 1.20+
### 开发调试方式
```bash
go mod tidy
go run test/test.go
```
### 本地测试 tags
```
# 仅编译基础 test
go build -tags=localtest ./test

# AI 测试
go build -tags=localtest_ai ./test

# 进房欢迎测试
go build -tags=localtest_entry ./test
```
### 鸣谢
https://github.com/Akegarasu/blivedm-go
