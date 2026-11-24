-- Opt-out for status-change emails. 1 = send (the default, so existing users keep mail).
ALTER TABLE users ADD COLUMN notify_status INTEGER NOT NULL DEFAULT 1;
