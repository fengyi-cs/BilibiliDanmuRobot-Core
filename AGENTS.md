# CORE KNOWLEDGE BASE

## OVERVIEW
Go core for Bilibili danmu handling; layered handler/logic/http/svc.

## STRUCTURE
```
BilibiliDanmuRobot-Core/
├── handler/            # websocket handlers
├── logic/              # business logic
├── http/               # Bilibili API wrappers
├── svc/                # service context + deps
├── entity/             # DTOs and response types
├── test/               # build-tagged test mains
└── blivedm-go/         # embedded client library
```

## WHERE TO LOOK
| Task | Location | Notes |
|------|----------|-------|
| Handler entry | handler/base.go | WsHandler setup |
| Danmu events | handler/receiveDanmu.go | DANMU_MSG dispatch |
| Business logic | logic/ | robot, sign-in, keyword, etc. |
| External API | http/ | Bilibili API wrappers |
| Service context | svc/servicecontext.go | Config + DB models |
| Test context | svc/test_context.go | NewTestServiceContext() |
| Entities | entity/ | response and DTO types |

## CONVENTIONS
- Layer flow: handler -> logic -> http/svc.
- Config is centralized in config/.
- Tests are build-tagged mains in test/ (localtest*).

## ANTI-PATTERNS (THIS PROJECT)
- Avoid absolute replace paths in go.mod.
- Do not mix test mains without build tags.
