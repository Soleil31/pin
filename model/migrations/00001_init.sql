-- +goose Up
-- +goose StatementBegin
create schema if not exists users;
set search_path to users, public;

-- ------------------------------------------------------------------
-- Core user tables
-- ------------------------------------------------------------------

create table if not exists "user" (
    tg_id                bigint  not null primary key,
    onboarding_completed boolean not null default false
);

create table if not exists user_lifecycle (
    user_tg_id bigint    not null primary key,
    created_at timestamp not null,
    updated_at timestamp not null
);

-- ------------------------------------------------------------------
-- Pinterest account + OAuth token (thesis 2.1.4)
-- ------------------------------------------------------------------

create table if not exists pinterest_account (
    id                bigserial  not null primary key,
    user_tg_id        bigint     not null,
    pinterest_user_id text       not null,
    username          text       null,
    created_at        timestamp  not null,
    updated_at        timestamp  not null
);

create unique index if not exists idx_pinterest_account_user_id
    on pinterest_account (user_tg_id, pinterest_user_id);

create table if not exists pinterest_token (
    id                   bigserial not null primary key,
    pinterest_account_id bigint    not null unique
        references pinterest_account (id) on delete cascade,
    access_token         text      not null,
    refresh_token        text      not null,
    expires_at           timestamp not null,
    scope                text      null,
    token_type           varchar(32) null
);

-- ------------------------------------------------------------------
-- AI analyses (the 7 parallel agents from thesis 2.1.2)
-- ------------------------------------------------------------------

create table if not exists ai_analysis (
    id                   bigserial  not null primary key,
    user_tg_id           bigint     not null,
    pinterest_account_id bigint     null references pinterest_account (id) on delete set null,
    analysis_type        varchar(50) not null,
    input_data           jsonb      null,
    result_text          text       null,
    result_json          jsonb      null,
    status               varchar(20) not null,
    error_message        text       null,
    created_at           timestamp  not null,
    completed_at         timestamp  null
);

create index if not exists idx_ai_analysis_user on ai_analysis (user_tg_id);
create index if not exists idx_ai_analysis_type on ai_analysis (analysis_type);

create table if not exists onboarding_composite_analysis (
    id                        bigserial  not null primary key,
    user_tg_id                bigint     not null,
    pinterest_account_id      bigint     null references pinterest_account (id) on delete cascade,
    detected_niche            text       null,
    trends_analysis_id        bigint     null references ai_analysis (id) on delete set null,
    stats_analysis_id         bigint     null references ai_analysis (id) on delete set null,
    seo_analysis_id           bigint     null references ai_analysis (id) on delete set null,
    content_analysis_id       bigint     null references ai_analysis (id) on delete set null,
    competitor_analysis_id    bigint     null references ai_analysis (id) on delete set null,
    audience_analysis_id      bigint     null references ai_analysis (id) on delete set null,
    campaign_plan_analysis_id bigint     null references ai_analysis (id) on delete set null,
    critique_analysis_id      bigint     null references ai_analysis (id) on delete set null,
    status                    varchar(20) not null,
    completed_count           int        not null,
    total_count               int        not null,
    created_at                timestamp  not null,
    completed_at              timestamp  null
);

-- ------------------------------------------------------------------
-- Image generations (duplicate detection level 1 lives here)
-- ------------------------------------------------------------------

create table if not exists image_generation (
    id              bigserial   not null primary key,
    task_id         text        not null unique,
    user_tg_id      bigint      not null,
    provider        text        not null,
    purpose         text        not null,
    prompt          text        not null,
    status          text        not null,
    result_json     text        null,
    error_message   text        null,
    retry_count     int         not null default 0,
    created_at      timestamp   not null,
    updated_at      timestamp   not null
);

create index if not exists idx_image_generation_status on image_generation (status);
create index if not exists idx_image_generation_updated on image_generation (updated_at);

-- ------------------------------------------------------------------
-- Autopost campaigns (duplicate detection level 2 lives here — TryClaim)
-- ------------------------------------------------------------------

create table if not exists pinterest_autopost_campaign (
    id                   bigserial   not null primary key,
    pinterest_account_id bigint      not null references pinterest_account (id) on delete cascade,
    user_tg_id           bigint      not null,
    name                 text        not null,
    enabled              boolean     not null default true,
    board_id             text        not null,
    prompt               text        not null,
    title_template       text        null,
    description_template text        null,
    daily_pins           int         not null default 1,
    next_run_at          timestamp   null,
    last_run_at          timestamp   null,
    last_published_at    timestamp   null,
    created_at           timestamp   not null,
    updated_at           timestamp   not null
);

create index if not exists idx_campaign_enabled_next_run
    on pinterest_autopost_campaign (enabled, next_run_at);

-- ------------------------------------------------------------------
-- Published pins (duplicate detection level 1 — HasPinterestPinForTaskID)
-- ------------------------------------------------------------------

create table if not exists pinterest_pin (
    id                             bigserial not null primary key,
    pinterest_account_id           bigint    not null references pinterest_account (id) on delete cascade,
    pinterest_autopost_campaign_id bigint    null  references pinterest_autopost_campaign (id) on delete set null,
    pin_id                         text      not null unique,
    pin_url                        text      not null,
    board_id                       text      not null,
    task_id                        text      null,
    title                          text      null,
    description                    text      null,
    created_at                     timestamp not null
);

create index if not exists idx_pinterest_pin_task on pinterest_pin (task_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
drop table if exists pinterest_pin;
drop table if exists pinterest_autopost_campaign;
drop table if exists image_generation;
drop table if exists onboarding_composite_analysis;
drop table if exists ai_analysis;
drop table if exists pinterest_token;
drop table if exists pinterest_account;
drop table if exists user_lifecycle;
drop table if exists "user";
drop schema if exists users;
-- +goose StatementEnd
