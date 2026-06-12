# CORE HANDLER KNOWLEDGE BASE

## OVERVIEW
Event-ingress layer: websocket lifecycle, event handler registration, and dispatch into logic modules.

## STRUCTURE
```
handler/
├── base.go                # wsHandler lifecycle, config reload, logic bootstrap
├── receiveDanmu.go        # DANMU_MSG ingress
├── welcomeEntryEffect.go  # entry-effect welcome events
├── welcomeInteractWord.go # interaction-word welcome events
├── thankGifts.go          # gift acknowledgement flow
├── pkBattleStart.go       # PK battle start events
├── pkBattleEnd.go         # PK battle end events
├── redPocket.go           # red-pocket events
├── anchorLotStart.go      # anchor lot events
├── blockUser.go           # moderation/block events
└── goodbye.go             # room leave/farewell events
```

## WHERE TO LOOK
| Task | Location | Notes |
|------|----------|-------|
| Handler startup | `base.go` | creates ws client + service context + goroutines |
| Logic wiring | `base.go` | starts send/robot/danmu/interact/thanks/pk flows |
| Runtime reload | `base.go` | room/config switch + client reset semantics |
| Danmu ingress | `receiveDanmu.go` | main chat-message routing path |
| Specific event handling | `*.go` event files | one event concern per file |

## CONVENTIONS
- Keep handler responsibilities at orchestration level; delegate business decisions to `logic/`.
- Manage long-running loops via contexts and explicit cancellation paths.
- Register/parse event payloads in handler, then enqueue/process downstream through logic channels.
- Preserve room-switch/reload behavior invariants in `base.go`.

## ANTI-PATTERNS
- Do not embed heavy business logic or persistence policy directly in event handlers.
- Do not block event handlers with long synchronous network calls when queue-based flow exists.
- Do not bypass service context initialization paths provided by handler bootstrap.

## COMMANDS
```bash
go -C BilibiliDanmuRobot-Core build ./handler
go -C BilibiliDanmuRobot-Core build ./...
```
