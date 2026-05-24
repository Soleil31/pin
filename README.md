# Дипломная практика — артефакты

Папка содержит материалы к учебной (проектно-технологической) практике по
теме «Разработка и исследование мультиагентной системы автоматической
генерации персонализированного контента для социальных медиа на основе RAG
и детекции дубликатов».

```
thesis/
├── model/           — МОДЕЛЬ. Компилируемый slim-бот, выделенный из прод-системы.
├── experiment/      — ЭКСПЕРИМЕНТ. SQL-запросы и результаты замеров с продакшена.
└── README.md        — этот файл (мэппинг тезисов отчёта на код).
```

## Что такое МОДЕЛЬ

`model/` — это самостоятельный Go-проект, собранный из продакшен-кода
боевой системы (Telegram-бот `@boostpin_bot`). Из прода вычленены только
те компоненты, которые реализуют тезисы отчёта; бизнес-логика (платежи,
партнёрская программа, карусели, телеграм-канал автопостинг и т.п.)
вынесена за скобки.

В результате получается компактный, целиком читаемый проект
(~3000 строк Go + SQL), который компилируется командой `go build ./...` и
поднимается локально через `docker-compose` + `task migrate-up` +
`task run`.

## Соответствие кода и разделов отчёта

| Раздел отчёта | Тезис | Где в коде |
|---|---|---|
| 1.2.1 | Параллельная оркестрация AI-агентов через горутины и каналы | [`internal/service/onboarding.go`](model/internal/service/onboarding.go) — `RunOnboardingAnalyses`, `errgroup.WithContext` + 7 `g.Go(...)` |
| 1.2.1 | Мультиагентная коллаборация: 8-й агент-критик после `g.Wait()` | [`internal/service/onboarding.go`](model/internal/service/onboarding.go) — `runOnboardingCritique`; [`pkg/gemini/critique.go`](model/pkg/gemini/critique.go) — `SynthesizeOnboardingCritique` |
| 1.2.2 | Gemini как провайдер, Strict JSON Schema | [`pkg/gemini/client.go`](model/pkg/gemini/client.go) — поля `ResponseFormat`, конвертер `OpenAISchemaToGenai` |
| 1.2.3 | RAG через Gemini Google Search grounding | [`pkg/gemini/client.go`](model/pkg/gemini/client.go) — `UseGoogleSearch` ведёт к `config.Tools = [...GoogleSearch...]` |
| 1.2.4 / 2.1.3 Уровень 1 | Идемпотентность `task_id` → один результат | [`internal/repository/generations.go`](model/internal/repository/generations.go) — `HasPinterestPinForTaskID` |
| 2.1.3 Уровень 2 | Lease-based claiming (атомарный UPDATE) | [`internal/repository/autopost.go`](model/internal/repository/autopost.go) — `TryClaimCampaignRun` |
| 2.1.3 Уровень 3 | `sanitizeVariants` — нормализация + дедупликация текстовых вариантов | [`pkg/pinterest/pintext/pintext.go`](model/pkg/pinterest/pintext/pintext.go) — функция `sanitizeVariants`, вызывается из `GenerateTitles` и `GenerateDescriptions` |
| 2.1.3 Уровень 4 | Cooldown по хешу контента | [`internal/service/autopost.go`](model/internal/service/autopost.go) — `isInCooldown`, `setCooldown`, `cooldownKey` |
| 2.1.3 Уровень 5 | Double-tap protection | [`internal/service/autopost.go`](model/internal/service/autopost.go) — `claimDoubleTap` |
| 2.1.2 | Watchdog-паттерн (2 мин tick, 10 мин stale, 2 ч timeout) | [`internal/service/watchdog.go`](model/internal/service/watchdog.go) — `RunWatchdogLoop`, `recoverGeneration` |
| 2.1.4 | OAuth 2.0 Authorization Code Grant | [`internal/service/pinterest.go`](model/internal/service/pinterest.go) — `BuildPinterestAuthURL`, `HandlePinterestCallback`, обмен кода через `POST /v5/oauth/token` |
| 2.1.4 | Pinterest API v5 — публикация пина | [`internal/service/autopost.go`](model/internal/service/autopost.go) — `publishPinterestPin` (`POST /v5/pins` c `source_type=image_url`) |

Пакеты `pkg/gemini`, `pkg/pinterest`, `pkg/kie` перенесены из прода
как есть, с минимальным переименованием модуля (`boostpin → thesis`). Всё
что в `internal/` — написано под диплом, чтобы обойтись без лишних завязок
на прод-инфраструктуру (Redis, S3, миниапп и т.д.).

### О 8-м агенте (критике)

Исходный отчёт описывает семь параллельных агентов как fan-out с централизованной
агрегацией. В этой версии к ним добавлен восьмой — агент-критик
(`SynthesizeOnboardingCritique`), который запускается после `errgroup.Wait()`,
читает JSON-выходы семи параллельных агентов и синтезирует из них единый план,
подсвечивая противоречия и согласованные выводы. Это превращает
архитектуру из «независимых параллельных вызовов» в мультиагентную коллаборацию
с явной мета-ролью над результатами нижнего уровня.

В коде критик выделен в отдельный файл (`pkg/gemini/critique.go`), не запускается
параллельно с остальными семью, не использует Google Search (не ищет новые
данные, а рассуждает поверх уже собранных) и является опциональным — при
ошибке синтеза композитный онбординг всё равно считается завершённым.

## Что такое ЭКСПЕРИМЕНТ

`experiment/` содержит:

- `experiment.ipynb` — основной **Jupyter-ноутбук** эксперимента: EDA,
  обоснование выбора LLM-провайдера из 6 кандидатов, 4 отдельных
  эксперимента (параллелизм, надёжность, детекция дубликатов,
  скорость цикла), 11 графиков, пошаговые выводы. Все ячейки
  исполнены, output'ы и графики уже встроены — можно открывать
  и читать без перезапуска.
- `experiment.html` — тот же ноутбук в HTML-формате для быстрого
  просмотра без Jupyter.
- `metrics.sql` — набор запросов, которыми снимались цифры с
  продакшен-БД. Покрывает четыре критерия оценки из раздела 1.3.2
  отчёта.
- `results.md` — краткий текстовый отчёт по результатам замеров
  (дублирует ключевые цифры из ноутбука, удобен для чтения без
  раскрытия графиков).
- `build_notebook.py` — воспроизводимый генератор ноутбука;
  запускается, если надо пересобрать `experiment.ipynb` с новыми
  цифрами.
- `requirements.txt` — минимальный список Python-зависимостей
  для повторного запуска (pandas / matplotlib / seaborn /
  jupyter).

Выборка берётся с живой системы, у которой есть реальные пользователи —
поэтому цифры настоящие, а не синтетические.

### Как перезапустить ноутбук

```bash
cd experiment
pip install -r requirements.txt
python -m jupyter nbconvert --to notebook --execute experiment.ipynb --output experiment.ipynb
```

Либо открыть `experiment.ipynb` в Jupyter / VS Code и прогнать
«Run All».

## Как запустить модель локально

```bash
cd model
cp .env.example .env       # заполнить токены
task infra-up              # docker-compose: Postgres + Redis
task install-goose         # один раз
task migrate-up            # накатить схему
task run                   # long-polling Telegram + HTTP на :8000
```

После этого в Telegram:

- `/start` — регистрация в БД;
- `/connect` — получить ссылку на Pinterest OAuth и пройти её;
- `/analyze` — запуск 7 параллельных анализов (Gemini + Google Search);
- `/publish <board_id> <prompt>` — один полный цикл автопоста через все
  пять уровней детекции дубликатов.

Для успешного `/publish` нужен `board_id` существующей доски у
подключённого Pinterest-аккаунта (список досок удобно получить через
`curl https://api.pinterest.com/v5/boards -H "Authorization: Bearer <token>"`
из логов подключения).
