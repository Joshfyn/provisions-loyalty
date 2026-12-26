BEGIN;

ALTER TABLE purchase_orders
    DROP COLUMN cancelled_at;

-- an enum value can't be dropped, so the type is rebuilt without it; cancelled orders go back to draft
UPDATE purchase_orders SET status = 'draft' WHERE status = 'cancelled';

ALTER TYPE purchase_order_status RENAME TO purchase_order_status_old;
CREATE TYPE purchase_order_status AS ENUM ('draft', 'ordered', 'part_received', 'received');

ALTER TABLE purchase_orders
    ALTER COLUMN status DROP DEFAULT,
    ALTER COLUMN status TYPE purchase_order_status USING status::text::purchase_order_status,
    ALTER COLUMN status SET DEFAULT 'draft';

DROP TYPE purchase_order_status_old;

COMMIT;
