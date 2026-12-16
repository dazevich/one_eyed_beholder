# Tasks — Касса таверны

**Input** · [Spec](spec.md) · [Plan](plan.md) · [Data Model](data-model.md) · [OpenAPI](contracts/openapi.yaml) · [Quickstart](quickstart.md)

Этап 4 завершён 16 декабря 2026 года. [Результаты приёмки](quickstart.md#результаты-приёмки). Метка `[P]` допускает параллельное исполнение после выполнения зависимостей фазы. Метка `[USn]` указывает историю из спецификации.

## Phase 1 — Setup

- [x] T001 Инициализировать Go-модуль в `backend/go.mod` и React-проект в `frontend/package.json`, зафиксировать версии зависимостей.
- [x] T002 Подготовить сборку API и кассы в `backend/Dockerfile`, `frontend/Dockerfile`, базовый запуск с PostgreSQL в `compose.yaml` и параметры в `.env.example`.

## Phase 2 — Foundational

- [x] T003 Создать миграции ограничений, ключей и демоданных для всех классов и категорий в `backend/migrations/`. Подключить миграции к запуску в `compose.yaml` (FR-013).
- [x] T004 Реализовать подключение к PostgreSQL, транзакции, захват ключа, сохранение ответа и сравнение параметров в `backend/internal/store/` по `data-model.md` (FR-007, FR-011, FR-012).
- [x] T005 [P] Описать маршруты, валидацию и формат ошибок в `backend/internal/httpapi/` по `contracts/openapi.yaml` (FR-003).
- [x] T006 [P] Подготовить общий клиент API, снимок запроса, блокировку отправки и загрузку в `frontend/src/api/` (FR-010).

## Phase 3 — User Story 1 · Продажа (P1)

**Independent Test** · Продать три зелья за 19 gp и получить понятный отказ при попытке продать свиток воину.

- [x] T007 [P] [US1] Добавить проверки меню, приоритета ошибок, всех классов, скидки и граничного баланса в `backend/tests/orders_test.go` по сценариям US1.
- [x] T008 [P] [US1] Автоматизировать SCN-ORDER-DISCOUNT и SCN-ORDER-FIGHTER-SCROLL в `frontend/tests/orders.test.mjs` с проверками чека, баланса, остатка и сообщения об отказе.
- [x] T009 [US1] Реализовать оба GET и POST покупки в `backend/internal/httpapi/` и `backend/internal/orders/`. Соблюсти порядок правил и атомарную запись через T004 (FR-001–FR-008).
- [x] T010 [US1] Реализовать выбор героя, меню, расчёт цены, подтверждение, ошибки и обновления после покупки в `frontend/src/App.tsx` и `frontend/src/orders/` (FR-001–FR-008).

## Phase 4 — User Story 2 · Сдача лута (P1)

**Independent Test** · При пустом складе начислить 8 gp герою с 10 gp. Проверить 18 gp и отклонение дробных значений.

- [x] T011 [US2] Добавить проверки SCN-LOOT-SUCCESS и SCN-INPUT-NON-INTEGER для обеих операций в `backend/tests/inputs_test.go` (FR-003, FR-009).
- [x] T012 [US2] Реализовать начисление по ID из пути через T004 и возврат баланса в `backend/internal/httpapi/loot.go` (FR-009).
- [x] T013 [US2] Подключить форму лута, проверку ввода и обновление кошелька в `frontend/src/loot/` и `frontend/src/App.tsx` (FR-003, FR-009).

## Phase 5 — User Story 3 · Повторы и конкуренция (P1)

**Independent Test** · Проверить восемь сценариев US3, включая сохранённый ответ после потери связи и два одновременных заказа на последний товар.

- [x] T014 [P] [US3] Проверить повторы покупки и лута, сохранённый отказ, конфликт параметров и одновременные повторы в `backend/tests/idempotency_test.go` (FR-010–FR-012).
- [x] T015 [P] [US3] Проверить SCN-ORDER-RACE-STOCK и SCN-ORDER-RACE-WALLET параллельными запросами к PostgreSQL в `backend/tests/concurrency_test.go`, сверить ответы и конечные данные (FR-007).
- [x] T016 [US3] Добавить повтор из снимка для обеих форм и обработку сбоя обновления списков в `frontend/src/api/` и `frontend/src/App.tsx`. Проверить SCN-PENDING и смену героя (FR-010).
- [x] T017 [US3] Запустить тесты P1, проверить базовый режим RUN-01 из `quickstart.md` и записать адрес кассы и команды в `README.md` (FR-013).

## Phase 6 — User Story 4 · Защищённый режим (P2)

**Independent Test** · Выполнить RUN-02 в новой сессии и после входа.

- [x] T018 [US4] Добавить Authelia, прокси и демонстрационный вход в `infra/auth/`, `.env.example` и `compose.yaml`. Закрыть прямой доступ в обоих защищённых режимах (FR-014).
- [x] T019 [US4] Проверить RUN-02 для страницы и четырёх операций. Описать вход и смену профиля в `README.md`.

## Phase 7 — User Story 5 · Мониторинг (P3)

**Independent Test** · Выполнить RUN-03 и сверить три счётчика с тремя запросами.

- [x] T020 [P] [US5] Добавить в `backend/internal/metrics/` раздельный учёт оплаты, отказа и повтора, подключить его к обработке результатов API (FR-015).
- [x] T021 [US5] Настроить Prometheus, источник данных и дашборд Grafana в `infra/observability/` и `compose.yaml`. Проверить RUN-03 и указать адрес в `README.md` (FR-014, FR-015).

## Phase 8 — Polish & cross-cutting concerns

- [x] T022 Сверить четыре операции с `contracts/openapi.yaml`, результаты 22 сценариев и RUN-01–RUN-03 с `spec.md` и `quickstart.md`. Проверить комплект сдачи по `README.md` и `.env.example`.

- [x] T023 Реализовать пополнение склада, статус, таймер и обновление меню (FR-016).

## Dependencies & Execution Order

T001 → T002 → T003. После T003 можно параллельно выполнить T004, T005 и T006. После общей основы US1 и US2 используют один экран и общие маршруты, поэтому интеграция выполняется последовательно. Внутри US1 параллельны T007 и T008, внутри US3 — T014 и T015.

Базовая поставка готова после US1–US3 и RUN-01. После T017 можно параллельно подготовить авторизацию T018 и метрики T020. Для T021 нужны T019 и T020. Завершающая проверка T022 охватывает все режимы.
