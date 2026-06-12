# CORE LOGIC KNOWLEDGE BASE

## OVERVIEW
Business-behavior layer for outgoing danmu, robot replies, thanks/PK flows, and specialized danmu workflows.

## STRUCTURE
```
logic/
├── send_bullet.go       # outbound queue + send pacing
├── robot_bullet.go      # robot reply queue + mode routing
├── thanks_bullet.go     # thank-you message flow
├── thanks_bullet_test.go
├── interract_bullet.go  # interaction event handling
├── pk_bullet.go         # PK battle message behavior
└── danmu/               # danmu-specific subdomain logic
```

## WHERE TO LOOK
| Task | Location | Notes |
|------|----------|-------|
| Outbound send pipeline | `send_bullet.go` | queue, split, throttle, actual send call |
| Robot response flow | `robot_bullet.go` | ChatGPT/Qingyunke mode switch + fallback |
| Thanks behavior | `thanks_bullet.go` | gratitude message rules |
| PK logic | `pk_bullet.go` | PK event-specific messaging |
| Danmu subdomain | `danmu/` | focused logic outside top-level message flows |

## CONVENTIONS
- Keep producer/consumer boundaries explicit: enqueue first, process in dedicated loops.
- Reuse central sender path (`PushToBulletSender`) for outbound message delivery.
- Respect pacing and split rules before calling network send APIs.
- Keep provider-specific robot behavior behind mode switches, not spread across handlers.

## ANTI-PATTERNS
- Do not bypass queues with ad-hoc goroutines that send directly.
- Do not introduce blocking operations that starve long-running consumer loops.
- Do not couple logic package to UI/CLI concerns.

## COMMANDS
```bash
go -C BilibiliDanmuRobot-Core build ./logic
go -C BilibiliDanmuRobot-Core build ./...
```
