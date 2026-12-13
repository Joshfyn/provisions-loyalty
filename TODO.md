# TODO

Work found while building that is not part of the current ticket.

## Conventions not yet applied to older code

- [ ] `backend/loyalty/service/*.go` (all but `purchasing.go`): error bodies are `gin.H{"error": ...}`; move to `dto.ErrorResponse` with a code.
- [ ] `backend/loyalty/service/*_test.go` (all but `suite_test.go` and `purchasing_test.go`): plain `t.Run` tests; move into `TestSuiteData` with testify and table fields.
- [ ] `backend/loyalty/dto/*.go`, `backend/loyalty/model/*.go`: exported types and functions without one-line doc comments.
- [ ] `backend/loyalty/model/*.go` (all but `purchasing.go`): SQL strings not in the aligned UPPERCASE style.
- [ ] `backend/lib/**`, `backend/loyalty/**`: imports not split into stdlib, third party and project groups.
- [ ] `migrations/001_*.sql` to `005_*.sql`: old numbered files with no `.down.sql`. Leave them as they are (merged), but the migrate tool should learn to run down files if rollbacks are needed.
- [ ] `backend/logger`: `Errorf` calls have no priority field; add priorities like school-invoice's `clog` (p1 to p4).
- [x] `backend/Makefile`: added `generate` (mockery, pinned `MOCKERY_VERSION`), `vet` and `test`.

## Messaging

- [ ] `backend/lib/webhook/signature.go`: the Termii signature scheme (HMAC-SHA512 in `X-Termii-Signature`) is not confirmed from Termii's docs; check it in the Termii dashboard before going live.
- [ ] `backend/lib/sender/termii.go`: the send request follows Termii's `/api/sms/send` as commonly documented; check it with a real key.
- [ ] `backend/lib/sender/whatsapp.go`: sends free text, which WhatsApp only allows within 24 hours of the customer's last message. PL-16 switches receipts to approved templates.
- [ ] `backend/engagement/service/webhook.go`: STOP replies by SMS are not received yet; Termii inbound messages need their own webhook.
- [ ] `backend/engagement/service/worker.go`: if a copy stops after a provider accepted a message but before saving it, the message can be sent again when its lease ends. Neither provider takes an idempotency key to stop this.
