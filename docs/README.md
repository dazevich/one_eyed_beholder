# Материалы разработки

[Запуск кассы](../README.md) · [Проверка приложения](specs/001-tavern/quickstart.md) · [Макеты и скриншоты](specs/001-tavern/design.md)

## Бизнес-модель

В [BPIDE](bp_model/README.md) описали четыре процесса — выбор героя и просмотр баланса, показ доступного меню, продажу товара и приём лута. Зафиксировали 17 правил и 22 сценария. Строгая проверка `bpctl validate --strict --workspace docs/bp_model` прошла без диагностик.

<details>
<summary>Примеры процессов, сценариев и правил в BPIDE</summary>

![Процесс загрузки героев и отображения баланса в BPIDE](assets/bpide/bpide-adventurer-balance-process.png)

![Сценарий приоритета проверки склада](assets/bpide/bpide-stock-priority-scenario.png)
![Сущность «Герой»](assets/bpide/bpide-adventurer-entity.png)
![Правила и таблицы решений](assets/bpide/bpide-rules-and-decisions.png)

</details>

## Спецификация и контракты

Спецификация `001-tavern` оформлена по шаблонам [GitHub Spec Kit](https://github.com/github/spec-kit). [Конституция проекта](../.specify/memory/constitution.md) закрепляет приоритет исходного задания. Сценарии BPIDE входят в критерии приёмки пользовательских историй.

| Документ | Что в нём искать |
| --- | --- |
| [Спецификация](specs/001-tavern/spec.md) | Пять пользовательских историй, требования и критерии успеха |
| [OpenAPI](specs/001-tavern/contracts/openapi.yaml) | Контракты четырёх основных операций, портретов и состояния склада |
| [План](specs/001-tavern/plan.md) | Архитектура, обработка ошибок, транзакции и режимы запуска |
| [Решения](specs/001-tavern/research.md) и [модель данных](specs/001-tavern/data-model.md) | Ответы на вопросы BPIDE, ограничения и жизненный цикл ключа |
| [Задачи](specs/001-tavern/tasks.md) | Порядок реализации, зависимости и проверки по историям |
| [Чек-лист спецификации](specs/001-tavern/checklists/requirements.md) и [приёмка кассы](specs/001-tavern/quickstart.md) | Проверки документации и приложения |
