-- 0001_auth.sql — auth tables for Immortal.
-- Additive only (new tables, no changes to existing data).
-- Apply ONCE against the hosted Postgres database, e.g.:
--   psql "$DATABASE_URL" -f migrations/0001_auth.sql
-- The server never runs migrations automatically.

create table if not exists users (
    id                bigint generated always as identity primary key,
    email             text not null unique,
    password_hash     text, -- null when the account only signs in via GitHub/Google
    email_verified_at timestamptz,
    github_id         text unique,
    google_sub        text unique,
    created_at        timestamptz not null default now()
);

create table if not exists sessions (
    id         bigint generated always as identity primary key,
    token_hash text not null unique, -- sha256 of the cookie token, never the token itself
    user_id    bigint not null references users (id) on delete cascade,
    expires_at timestamptz not null,
    created_at timestamptz not null default now()
);
create index if not exists sessions_user_id_idx on sessions (user_id);

create table if not exists otp_codes (
    id         bigint generated always as identity primary key,
    email      text not null,
    code_hash  text not null, -- sha256(email + code); codes are never stored in plain text
    attempts   int not null default 0,
    expires_at timestamptz not null,
    used_at    timestamptz,
    created_at timestamptz not null default now()
);
create index if not exists otp_codes_email_idx on otp_codes (email, id desc);

create table if not exists password_resets (
    id         bigint generated always as identity primary key,
    token_hash text not null unique,
    user_id    bigint not null references users (id) on delete cascade,
    expires_at timestamptz not null,
    used_at    timestamptz,
    created_at timestamptz not null default now()
);
create index if not exists password_resets_user_id_idx on password_resets (user_id);
