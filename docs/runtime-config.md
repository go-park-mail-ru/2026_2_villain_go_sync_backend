# Runtime Config для frontend HireNoon

`GET /api/runtime-config` возвращает только настройки, которые продуктовый backend разрешил для frontend.

Запрашивайте endpoint с cookie `access_token`. Сервер берёт ID пользователя из JWT и возвращает готовые boolean для флагов. Результат можно использовать, чтобы скрыть или отключить кнопку создания вакансии или отправки отклика. Backend также проверяет флаг при записи и отвечает `403 {"error":"feature disabled"}`, если флаг успел измениться между чтением и отправкой формы.

Загрузите настройки сразу после входа и обновляйте их каждые 15 секунд. Сохраняйте предыдущие настройки при временной ошибке сети. При смене пользователя или выходе остановите опрос и очистите настройки предыдущей сессии.

```js
function watchRuntimeConfig(onConfig, onUnauthorized) {
  const controller = new AbortController()
  let pending = false

  async function refresh() {
    if (pending) return
    pending = true
    try {
      const response = await fetch('/api/runtime-config', {
        credentials: 'same-origin',
        cache: 'no-store',
        signal: controller.signal,
      })
      if (response.status === 401) {
        stop()
        onUnauthorized()
        return
      }
      if (response.ok) {
        const { data } = await response.json()
        if (!controller.signal.aborted) onConfig(data)
      }
    } catch {
    } finally {
      pending = false
    }
  }

  function stop() {
    clearInterval(timer)
    controller.abort()
  }

  const timer = setInterval(refresh, 15_000)
  void refresh()
  return stop
}
```


## Ответ

```json
{
  "data": {
    "configs": {"vacancy.max_categories": 5},
    "flags": {
      "application.applications_enabled": true,
      "vacancy.creation_enabled": true
    }
  }
}
```

При отсутствующей или недействительной сессии ответ — `401 {"error":"unauthorized"}`. Оба ответа содержат `Cache-Control: private, no-store` и `Vary: Cookie`. Сервер обновляет снимок каждые 15 секунд и сохраняет последний корректный при временном сбое. Если снимка или ключа ещё нет, используются значения из примера.

`vacancy.max_categories` принимает JSON-целое от 1 до 100. Значение другого типа или вне диапазона заменяется на 5. Новый лимит применяется при создании вакансии и при явной замене списка категорий. Уменьшение лимита сохраняет существующие категории.

Настройка потребителей описана в [инструкции по деплою](onlineconf-deployment.md).
