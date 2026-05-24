-- Запросы для эксперимента к дипломной работе "Разработка и исследование
-- мультиагентной системы автоматической генерации персонализированного
-- контента для социальных медиа на основе RAG и детекции дубликатов".
--
-- Все запросы read-only. Схема users, timestamps в UTC.
-- Сгруппированы по критериям оценки из раздела 1.3.2 отчёта.

-- =============================================================
-- 0. Масштаб: что вообще у нас работает в проде
-- =============================================================

-- 0.1 Сводка по пользователям и контенту
select
    (select count(*) from users.user)                                 as total_users,
    (select count(*) from users.user where onboarding_completed)      as onboarded_users,
    (select count(*) from users.pinterest_account)                    as pinterest_accounts,
    (select count(*) from users.pinterest_autopost_campaign)          as campaigns_total,
    (select count(*) from users.pinterest_autopost_campaign
        where enabled = true)                                          as campaigns_enabled,
    (select count(*) from users.pinterest_pin)                        as pins_total,
    (select count(*) from users.image_generation)                     as generations_total,
    (select count(*) from users.ai_analysis)                          as ai_analyses_total;

-- 0.2 Активность за последние 30 дней
select
    count(*) filter (where created_at > now() - interval '7 days')   as pins_last_7d,
    count(*) filter (where created_at > now() - interval '30 days')  as pins_last_30d
from users.pinterest_pin_lifecycle;


-- =============================================================
-- 1. Скорость полного цикла генерации (критерий: скорость)
-- =============================================================

-- 1.1 Среднее/медианное время от создания задачи до завершения,
-- в разрезе провайдера. updated_at проставляется при переходе в
-- status = 'published' или 'failed'.
select
    provider,
    count(*)                                                          as total,
    count(*) filter (where status = 'published')                        as succeeded,
    round(avg(extract(epoch from (updated_at - created_at)))
        filter (where status = 'published')::numeric, 1)                as avg_seconds,
    round((percentile_cont(0.5) within group (
        order by extract(epoch from (updated_at - created_at))
    ) filter (where status = 'published'))::numeric, 1)                 as p50_seconds,
    round((percentile_cont(0.95) within group (
        order by extract(epoch from (updated_at - created_at))
    ) filter (where status = 'published'))::numeric, 1)                 as p95_seconds
from users.image_generation
where created_at > now() - interval '30 days'
group by provider
order by total desc;

-- 1.2 Распределение времени жизни автопост-задач: сколько проходит
-- от создания image_generation до появления pin в pinterest_pin.
-- Показывает полный цикл: промпт -> картинка -> публикация в Pinterest.
select
    count(*)                                                          as pairs,
    round(avg(extract(epoch from (pin_lc.created_at - gen.created_at)))::numeric, 1)
                                                                      as avg_seconds,
    round((percentile_cont(0.5) within group (
        order by extract(epoch from (pin_lc.created_at - gen.created_at))
    ))::numeric, 1)                                                   as p50_seconds,
    round((percentile_cont(0.95) within group (
        order by extract(epoch from (pin_lc.created_at - gen.created_at))
    ))::numeric, 1)                                                   as p95_seconds
from users.image_generation            as gen
join users.pinterest_pin               as pin    on pin.task_id = gen.task_id
join users.pinterest_pin_lifecycle     as pin_lc on pin_lc.pinterest_pin_id = pin.id
where gen.purpose = 'pinterest_autopost'
    and gen.status = 'published'
    and gen.created_at > now() - interval '30 days';


-- =============================================================
-- 2. Параллелизм 7 агентов: O(n) -> O(1)
-- =============================================================

-- 2.1 Время одного агента (одного анализа). 7 типов из 1.2.1 отчёта:
-- onboarding_trends / stats / seo / content / competitor / audience / campaign_plan.
select
    analysis_type,
    count(*) filter (where status = 'completed')                      as completed,
    round(avg(extract(epoch from (completed_at - created_at)))
        filter (where status = 'completed')::numeric, 1)              as avg_seconds,
    round((percentile_cont(0.5) within group (
        order by extract(epoch from (completed_at - created_at))
    ) filter (where status = 'completed'))::numeric, 1)               as p50_seconds
from users.ai_analysis
where analysis_type like 'onboarding_%'
    and created_at > now() - interval '30 days'
group by analysis_type
order by analysis_type;

-- 2.2 Суммарное время всего онбординга (все 7 агентов параллельно).
-- Если параллелизм реально есть: общий latency ~ max(одного агента),
-- а не sum. Сравнивается с результатом 2.1.
select
    count(*) filter (where status = 'completed')                      as runs,
    round(avg(extract(epoch from (completed_at - created_at)))
        filter (where status = 'completed')::numeric, 1)              as avg_seconds,
    round((percentile_cont(0.5) within group (
        order by extract(epoch from (completed_at - created_at))
    ) filter (where status = 'completed'))::numeric, 1)               as p50_seconds,
    round((percentile_cont(0.95) within group (
        order by extract(epoch from (completed_at - created_at))
    ) filter (where status = 'completed'))::numeric, 1)               as p95_seconds
from users.onboarding_composite_analysis
where created_at > now() - interval '30 days';


-- =============================================================
-- 3. Надёжность (критерий: надёжность)
-- =============================================================

-- 3.1 Статусы генераций — доля успешных / проваленных / зависших
select
    status,
    count(*)                                                          as count,
    round(100.0 * count(*) / sum(count(*)) over (), 2)                as pct
from users.image_generation
where created_at > now() - interval '30 days'
group by status
order by count desc;

-- 3.2 Работа watchdog: сколько задач восстановлено через retry.
-- retry_count > 0 и status = 'published' означает, что после первой
-- неудачи watchdog перезапустил и задача всё-таки завершилась.
select
    count(*) filter (where retry_count > 0 and status = 'published')    as recovered_by_watchdog,
    count(*) filter (where retry_count > 0 and status = 'failed')     as failed_after_retries,
    count(*) filter (where retry_count = 0 and status = 'published')    as succeeded_first_try,
    count(*) filter (where retry_count > 0)                           as total_retried,
    round(100.0 *
        count(*) filter (where retry_count > 0 and status = 'published') /
        nullif(count(*) filter (where retry_count > 0), 0), 2)        as recovery_rate_pct
from users.image_generation
where created_at > now() - interval '30 days';

-- 3.3 Распределение retry_count
select
    retry_count,
    count(*)                                                          as count
from users.image_generation
where created_at > now() - interval '30 days'
group by retry_count
order by retry_count;


-- =============================================================
-- 4. Детекция дубликатов (критерий: доля предотвращённых дубликатов)
-- =============================================================

-- 4.1 Уровень 1 — HasPinterestPinForTaskID.
-- Если механизм работает, на один task_id должен приходиться ровно
-- один pinterest_pin. Нарушение означает, что дубликат проскочил.
select
    count(*)                                                          as unique_task_ids,
    count(*) filter (where pin_count > 1)                             as task_ids_with_duplicates,
    coalesce(max(pin_count), 0)                                       as max_pins_per_task
from (
    select task_id, count(*) as pin_count
    from users.pinterest_pin
    where task_id is not null
    group by task_id
) as agg;

-- 4.2 Уровень 2 — lease-based claiming.
-- Сколько раз TryClaim сработал (last_run_at обновился) vs сколько раз
-- это привело к публикации (last_published_at). Разница = lease взят,
-- но генерация/публикация ещё не дошла или была пропущена.
select
    count(*)                                                          as campaigns,
    count(*) filter (where last_run_at is not null)                   as ever_claimed,
    count(*) filter (where last_published_at is not null)             as ever_published,
    count(*) filter (where last_run_at is not null
                      and last_published_at is null)                  as claimed_but_not_published
from users.pinterest_autopost_campaign
where enabled = true;

-- 4.3 Уровень 3 — sanitizeVariants.
-- Косвенная проверка: сколько пинов в одной кампании имеют полностью
-- одинаковый title или description. Если sanitizeVariants работает,
-- таких быть не должно (в пределах кампании).
select
    pinterest_autopost_campaign_id,
    count(*)                                                          as pins,
    count(distinct title)                                             as unique_titles,
    count(distinct description)                                       as unique_descriptions
from users.pinterest_pin
where pinterest_autopost_campaign_id is not null
    and title is not null
group by pinterest_autopost_campaign_id
having count(*) - count(distinct title) > 0
order by pins desc
limit 20;


-- =============================================================
-- 5. Распределение нагрузки между провайдерами (для наглядности)
-- =============================================================

select
    provider,
    count(*)                                                          as total,
    count(*) filter (where status = 'published')                        as succeeded,
    round(100.0 * count(*) filter (where status = 'published') /
        nullif(count(*), 0), 2)                                       as success_rate_pct
from users.image_generation
where created_at > now() - interval '30 days'
group by provider
order by total desc;
