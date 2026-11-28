-- Password changes are initiated by users from their account page.
-- Existing passwords, sessions, and business data are preserved.
ALTER TABLE users DROP COLUMN must_change_password;
