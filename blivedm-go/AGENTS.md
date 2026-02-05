# BLIVEDM-GO KNOWLEDGE BASE

## OVERVIEW
Embedded blivedm-go client library for Bilibili live danmu protocol.

## STRUCTURE
```
blivedm-go/
├── client/     # websocket client
├── message/    # event types
├── packet/     # protocol packets
├── api/        # request helpers
├── pb/         # generated protobuf types
└── utils/      # helpers
```

## WHERE TO LOOK
| Task | Location | Notes |
|------|----------|-------|
| Client websocket | client/ | connect + event loop |
| Message types | message/ | danmu/gift/guard/superchat |
| Protocol packets | packet/ | heartbeat + enter |
| API helpers | api/ | request helpers |
| Protobuf | pb/ | generated types |
| Utils | utils/ | json + strconv helpers |

## CONVENTIONS
- pb/ is generated; avoid manual edits.
- message/ mirrors Bilibili event types.

Upstream reference (for protocol behavior):
- https://github.com/Akegarasu/blivedm-go

## ANTI-PATTERNS (THIS PROJECT)
- Do not edit pb/dmv2.pb.go manually.
