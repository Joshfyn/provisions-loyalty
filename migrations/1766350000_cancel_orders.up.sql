ALTER TYPE purchase_order_status ADD VALUE IF NOT EXISTS 'cancelled';

ALTER TABLE purchase_orders
    ADD COLUMN cancelled_at TIMESTAMPTZ;
