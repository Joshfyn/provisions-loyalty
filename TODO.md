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
- [x] `backend/lib/sender/whatsapp.go`: messages now use approved templates (PL-16). Register them with Meta as listed in `docs/API.md`.
- [ ] `backend/engagement/service/webhook.go`: STOP replies by SMS are not received yet; Termii inbound messages need their own webhook.
- [ ] `backend/engagement/service/worker.go`: if a copy stops after a provider accepted a message but before saving it, the message can be sent again when its lease ends. Neither provider takes an idempotency key to stop this.

## Cashier app

- [ ] `frontend/`: for production, serve the built app (`frontend/dist`) and the API from one origin, for example behind nginx or from the loyalty service, instead of `vite preview`. The API has no CORS, so the two must share an origin.
- [x] `frontend/src/components/SettingsScreen.tsx`: the store name on receipts is fixed to "Provisions Store"; add a field for it.
- [x] `frontend/src/components/CustomerPhone.tsx`: the till can't record that a customer agrees to WhatsApp or SMS messages, so consent is set only through `PUT /api/v1/customers/:phone/consent`; add a consent tick at the till.

## Owner pages and receiving

- [x] `frontend/src/owner/ProductsView.tsx`: the owner can add products but not change a price, name or barcode from the dashboard yet; that still needs `PATCH /api/v1/products/:sku`.
- [x] `frontend/src/owner/StaffView.tsx`: a new PIN is typed into a browser prompt, which shows it on screen; use a proper PIN field.
- [x] `backend/loyalty/service/staff.go`: a wrong username answers faster than a wrong PIN, so timing can show which usernames exist; check the PIN against a dummy hash when the username is unknown.
- [x] `frontend/src/owner/OrdersView.tsx`: a draft or sent order can't be cancelled or deleted yet; that needs a cancel endpoint and status.
- [x] `frontend/src/owner/OrdersView.tsx`: reorder suggestions (`GET /api/v1/reorder-suggestions`) aren't shown on the Orders page yet, so the owner can't turn one into an order from there.
