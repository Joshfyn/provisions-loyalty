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
- [ ] `Makefile`: none yet. Add `generate` (mockery, pinned `MOCKERY_VERSION`) before the first external client lands in PL-13.
