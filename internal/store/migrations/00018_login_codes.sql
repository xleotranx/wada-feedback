-- Sign-in emails also carry a short code, for when the link opens in another
-- browser or app. The code is hashed and bound to the same browser intent.
ALTER TABLE login_tokens ADD COLUMN code_hash TEXT;
ALTER TABLE login_tokens ADD COLUMN code_attempts INTEGER NOT NULL DEFAULT 0;

-- Wrong codes per email, so guessing is capped across fresh requests too.
CREATE TABLE login_code_failures (
    email        TEXT    PRIMARY KEY COLLATE NOCASE,
    failures     INTEGER NOT NULL DEFAULT 0,
    window_start INTEGER NOT NULL
);
