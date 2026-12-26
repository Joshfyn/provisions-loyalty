BEGIN;

DROP TABLE stock_notes;
DROP TYPE stock_note_resolution;
ALTER TABLE stock_movements DROP COLUMN staff_id;

COMMIT;
