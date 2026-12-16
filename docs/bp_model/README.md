# Бизнес-модель таверны «У Одноглазого Бехолдера»

Откройте каталог `docs/bp_model` как workspace в Business Process IDE. Точка входа модели — [model.yaml](model.yaml). Артефакты имеют статус черновика. Критерии приёмки для всех 22 сценариев собраны в [SDD-спецификации](../specs/001-tavern/spec.md).

## Процессы

| Процесс | Вход в API |
| --- | --- |
| [Продать товар герою](processes/612ef773-5f9d-5ab5-9d94-af3d74c524a0.yaml) | `POST /api/v1/orders` |
| [Принять лут героя](processes/8c3ef5a7-d44b-57b7-ab26-3e9c6f715dec.yaml) | `POST /api/v1/adventurers/{id}/loot` |
| [Загрузить и показать меню](processes/c07255a5-2ffb-5c57-a07a-f202ecc0bc6a.yaml) | `GET /api/v1/menu` |
| [Загрузить героев и показать баланс](processes/eadaf320-75dd-5d6f-8eb9-e40c667bc4a9.yaml) | `GET /api/v1/adventurers` |

## Сценарии для SDD

В критериях приёмки и тестах можно ссылаться на поле `code` сценария BPIDE.

| Критерий | Сценарий |
| --- | --- |
| Покупка со скидкой, чек и обновление кассы | [SCN-ORDER-DISCOUNT](scenarios/94c4b166-47a8-5be9-aadd-bcccf37760f1.yaml) |
| Ошибка при покупке свитка за воина | [SCN-ORDER-FIGHTER-SCROLL](scenarios/b811f9d3-94f5-54d4-91ea-18ebea30854b.yaml) |
| Возврат к покупке после пополнения | [SCN-ORDER-LOOT-RETURN](scenarios/e03a8c6e-fda9-5e83-87d2-896220ebfb05.yaml) |
| Приём лута через вкладку при открытой покупке | [SCN-LOOT-DIRECT](scenarios/01684dde-f7bd-5135-b48a-d22ded77fb59.yaml) |
| Два заказа на последний товар | [SCN-ORDER-RACE-STOCK](scenarios/54624f90-2499-5673-92de-3d0050430708.yaml) |
| Два заказа расходуют один кошелёк | [SCN-ORDER-RACE-WALLET](scenarios/6c5205fa-ea30-5f41-8ad4-dc8aa4c9b3a0.yaml) |
| Повтор после потери ответа на покупку | [SCN-ORDER-REPLAY](scenarios/6301e26e-de01-5c8f-a16a-19fd45c30e5a.yaml) |
| Повтор после потери ответа на сдачу лута | [SCN-LOOT-REPLAY](scenarios/4cbe996d-e3d0-5f0f-9739-2111a8f2789a.yaml) |

Рабочие допущения по ключам отмечены тегом `допущение`. Вопросы из `questions/` связаны с проектными решениями в [research.md](../specs/001-tavern/research.md). Форматы запросов и ответов приведены в [OpenAPI](../specs/001-tavern/contracts/openapi.yaml).

## Проверка из корня репозитория

```sh
bpctl validate --strict --workspace docs/bp_model
bpctl lint --workspace docs/bp_model
bpctl export --format gherkin --workspace docs/bp_model
```
