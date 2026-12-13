-- "Beni hatırla" (#1167): a remembered sign-in gets the longer refresh
-- lifetime (JWT_REFRESH_REMEMBER_TTL). The flag lives on every token of the
-- session so a rotation keeps the same lifetime.
ALTER TABLE refresh_tokens ADD COLUMN remember BOOLEAN NOT NULL DEFAULT false;
