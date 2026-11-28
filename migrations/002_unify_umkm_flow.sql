-- All UMKM use one flow. Existing accounts, stock, and transactions are retained.
ALTER TABLE tenants DROP COLUMN mode;
