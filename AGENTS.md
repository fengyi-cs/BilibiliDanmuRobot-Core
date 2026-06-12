# CORE KNOWLEDGE BASE

## OVERVIEW
Go core for Bilibili danmu handling; layered handler/logic/http/svc.

This module is reused by the app module via `replace` in `BilibiliDanmuRobot-app/go.mod`.

Detailed child guides:
- `BilibiliDanmuRobot-Core/handler/AGENTS.md`
- `BilibiliDanmuRobot-Core/logic/AGENTS.md`
- `BilibiliDanmuRobot-Core/test/AGENTS.md`
- `BilibiliDanmuRobot-Core/blivedm-go/AGENTS.md`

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
| Handler details | handler/AGENTS.md | Event routing + lifecycle conventions |
| Danmu events | handler/receiveDanmu.go | DANMU_MSG dispatch |
| Business logic | logic/ | robot, sign-in, keyword, etc. |
| Logic details | logic/AGENTS.md | Send/robot/thanks/pk logic boundaries |
| External API | http/ | Bilibili API wrappers |
| Service context | svc/servicecontext.go | Config + DB models |
| Test context | svc/test_context.go | NewTestServiceContext() |
| Entities | entity/ | response and DTO types |
| Shared helpers | utiles/ | `GenerateQr()` used by login flows |

## CONVENTIONS
- Layer flow: handler -> logic -> http/svc.
- Config is centralized in config/.
- Tests are build-tagged mains in test/ (localtest*).
- Core expects runtime files under working directory: `etc/`, `token/`, `logs/`, `db/`.

## ANTI-PATTERNS (THIS PROJECT)
- Avoid absolute replace paths in go.mod.
- Do not mix test mains without build tags.
- Do not edit generated files:
  - `entity/types.go` (goctl)
  - `blivedm-go/pb/*.pb.go` (protoc)
