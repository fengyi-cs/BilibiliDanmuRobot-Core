# CORE TEST HARNESS KNOWLEDGE BASE

## OVERVIEW
Core tests are implemented as build-tagged `package main` harnesses under `test/`.

They are meant for local/manual verification, not as `go test` unit tests.

## WHERE TO LOOK
| Task | Location | Notes |
|------|----------|-------|
| Default local harness | `BilibiliDanmuRobot-Core/test/test.go` | `//go:build localtest` |
| AI welcome harness | `BilibiliDanmuRobot-Core/test/test_local_ai_welcome.go` | `//go:build localtest_ai` |
| Entry effect harness | `BilibiliDanmuRobot-Core/test/test_local_entry.go` | `//go:build localtest_entry` |
| Test service context | `BilibiliDanmuRobot-Core/svc/test_context.go` | `NewTestServiceContext(cfg)` |

## COMMANDS
```bash
# Compile-only (matches existing docs)
go -C BilibiliDanmuRobot-Core build -tags=localtest ./test
go -C BilibiliDanmuRobot-Core build -tags=localtest_ai ./test
go -C BilibiliDanmuRobot-Core build -tags=localtest_entry ./test

# Run harnesses
go -C BilibiliDanmuRobot-Core run -tags=localtest ./test
go -C BilibiliDanmuRobot-Core run -tags=localtest_ai ./test
go -C BilibiliDanmuRobot-Core run -tags=localtest_entry ./test
```

## CONVENTIONS
- Each harness file owns exactly one build tag.
- Harnesses construct a minimal `config.Config` and use `svc.NewTestServiceContext`.

## ANTI-PATTERNS (THIS MODULE)
- Do not add untagged `package main` files under `test/` (they will clash).
- Do not commit real AI/API tokens; keep placeholders and use env/config locally.
