-- UI and email language per account: 'en' or 'vi'. Existing rows keep English.
ALTER TABLE users ADD COLUMN lang TEXT NOT NULL DEFAULT 'en';
-- The language a sign-in link was requested in, carried to the account it creates.
ALTER TABLE login_tokens ADD COLUMN lang TEXT NOT NULL DEFAULT 'en';
