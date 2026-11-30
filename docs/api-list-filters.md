# Фильтры списков HireNoon

Все новые параметры необязательны. Текстовый поиск регистронезависимый и ищет буквальную подстроку. Недопустимое значение фильтра возвращает HTTP 400. Для списков с пагинацией `limit` принимает от 1 до 100 и по умолчанию равен 12. Следующую страницу запрашивайте с `cursor` из `pagination.next_cursor` и с теми же фильтрами и сортировкой. `pagination.total` учитывает фильтры по всем страницам. Для сортировки по дате создания дополнительным ключом служит ID записи.

## GET /api/vacancies

| Параметр | Допустимые значения | По умолчанию |
| --- | --- | --- |
| `query` | Подстрока названия вакансии или компании | Без поиска |
| `category_id` | Положительный ID категории | Все категории |
| `work_format` | `remote`, `hybrid`, `office` | Все форматы |
| `employment_type` | `full`, `part` | Все типы |
| `work_schedule` | `5_2`, `2_2`, `flexible`, `shift` | Все графики |
| `experience_level` | `no_experience`, `1_3`, `3_6`, `6_plus` | Любой опыт |
| `city` | Название города, регистр не учитывается | Все города |
| `salary_from`, `salary_to` | Неотрицательные суммы, нижняя граница не больше верхней | Без ограничения |
| `currency` | `RUB`, `USD`, `EUR` | `RUB` при фильтрации по сумме, иначе любая валюта |

Передавайте несколько значений категории, формата, занятости, графика, опыта или города повторением ключа. Внутри группы действует OR, между группами — AND. Диапазоны зарплат должны пересекаться. Единственная указанная в вакансии граница считается известной суммой. Вакансии без указанной суммы исключаются при фильтрации по зарплате. Порядок выдачи остаётся прежним, сначала старые. Поддерживаются также `category` по названию, `employer_id`, и псевдонимы `from` и `to` для зарплаты. Названия и ID категорий входят в одну группу OR. `GET /api/vacancy-categories` дополнительно возвращает `vacancy_count`.

```http
GET /api/vacancies?query=go&category_id=2&category_id=5&work_format=remote&work_format=hybrid&employment_type=full&work_schedule=5_2&experience_level=1_3&city=Moscow&salary_from=100000&salary_to=200000&currency=RUB
```

## GET /api/employer/vacancies

| Параметр | Допустимые значения | По умолчанию |
| --- | --- | --- |
| `query` | Подстрока названия вакансии | Без поиска |
| `applications` | `new` — есть отклики с текущим статусом `created`, `none` — откликов нет | Все вакансии |
| `deadline` | `soon` — от текущей даты до даты через семь дней включительно, `none` — дедлайн отсутствует | Любой дедлайн |
| `sort` | `newest`, `oldest` | Сначала старые, как в прежнем контракте |

Ключи `applications` и `deadline` можно повторять. Список ограничен вакансиями авторизованного работодателя.

```http
GET /api/employer/vacancies?query=backend&applications=new&deadline=soon&sort=newest&limit=10
```

## GET /api/resumes

Существующий параметр `seeker_id` обязателен. Массив `data` и правила доступа сохранены. Этот контракт выдаёт список без курсора.

| Параметр | Допустимые значения | По умолчанию |
| --- | --- | --- |
| `query` | Подстрока названия резюме или желаемой должности | Без поиска |
| `updated` | `all`, `week` — последние 7 суток, `month` — последние 30 суток | `all` |
| `sort` | `newest`, `oldest` по дате создания | Сначала недавние |

```http
GET /api/resumes?seeker_id=42&query=developer&updated=week&sort=oldest
```

## GET /api/seeker/applications

| Параметр | Допустимые значения | По умолчанию |
| --- | --- | --- |
| `query` | Подстрока названия вакансии или компании | Без поиска |
| `status_group` | `all`, `in_progress` (`created`, `reviewing`, `interview`), `completed` (`offer`, `rejected`) | `all` |
| `sort` | `newest`, `oldest` | Сначала недавние |

```http
GET /api/seeker/applications?query=studio&status_group=in_progress&sort=oldest
```

## GET /api/employer/applications и GET /api/vacancies/{id}/applicants

Оба списка подходят для доски, списка и карточек. Порядок выдачи — сначала недавние. Область доступа ограничена вакансиями работодателя, для чужой вакансии запрос по пути возвращает HTTP 403.

| Параметр | Допустимые значения | По умолчанию |
| --- | --- | --- |
| `query` | Подстрока имени, фамилии, полного имени, названия вакансии, названия резюме или желаемой должности из снимка резюме | Без поиска |
| `vacancy_id` | Положительный ID вакансии, применяется в общем списке | Все вакансии работодателя |
| `applied_from`, `applied_to` | Даты `YYYY-MM-DD` в UTC, обе включительно | Без ограничения периода |

```http
GET /api/employer/applications?vacancy_id=17&query=backend&applied_from=2026-11-01&applied_to=2026-11-30
GET /api/vacancies/17/applicants?query=anna&applied_from=2026-11-01&limit=20
```

## История статусов

В элементах трёх списков откликов появилось поле `status_history`. События упорядочены по времени, при равной дате — по ID события. Текущие поля `status`, `status_changed_at`, `reason_code` и `status_comment` сохранены.

```json
{
  "status_history": [
    {"status":"created","status_changed_at":"2026-11-01T10:00:00Z","reason_code":null,"status_comment":null},
    {"status":"rejected","status_changed_at":"2026-11-03T12:00:00Z","reason_code":"skills_mismatch","status_comment":"Для роли нужен опыт разработки на Go."}
  ]
}
```

Текст объяснения отказа передаётся работодателем в существующем поле `comment` при смене статуса. Он хранится в `application_status_history.comment` и возвращается как `status_comment` в текущем статусе и соответствующем событии истории. Причина отказа и её объяснение доступны соискателю и работодателю. Отдельного поля `reason_text` в действующем контракте нет. Внутренние заметки хранятся в `application_note` и в эти ответы не попадают. У события без комментария `status_comment` равен `null`.
