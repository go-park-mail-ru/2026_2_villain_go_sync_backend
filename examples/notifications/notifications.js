export function connectNotifications({
  userId, request, openApplication, history, alerts, indicators, onError = console.error,
}) {
  let stream;
  let retry;
  let stopped = false;
  let opened = false;
  let visit = 0;
  let readAt;
  const highlighted = new Set();
  let generation = 0;
  let lastShown = 0;
  const time = new Intl.DateTimeFormat('ru-RU', { dateStyle: 'short', timeStyle: 'short' });

  function run(action) {
    action().catch(onError);
  }

  async function refresh() {
    const current = ++generation;
    const [page, counts] = await Promise.all([
      opened ? request('/notifications') : null, request('/me/indicators'),
    ]);
    if (stopped || current !== generation) return;
    if (page) history.replaceChildren(...page.items.map(item => card(item, false)));
    for (const [field, dot] of Object.entries(indicators)) {
      const count = counts[field] ?? 0;
      dot.hidden = count === 0;
      dot.textContent = String(count);
    }
  }

  async function openHistory() {
    const current = ++visit;
    opened = false;
    ++generation;
    const page = await request('/notifications');
    if (stopped || current !== visit) return;
    highlighted.clear();
    for (const item of page.items) {
      if (!item.read_at) highlighted.add(item.id);
    }
    const markedAt = await request('/notifications/read-all?through_id=' + page.read_through, 'PATCH');
    if (stopped || current !== visit) return;
    readAt = markedAt;
    opened = true;
    await refresh();
  }

  function closeHistory() {
    ++visit;
    ++generation;
    opened = false;
    highlighted.clear();
    readAt = null;
    history.replaceChildren();
  }

  async function markSeen(id, through) {
    const query = through ? '?through=' + encodeURIComponent(through) : '';
    await request('/applications/' + id + '/seen' + query, 'PATCH');
    await refresh();
  }

  async function activate(item, element) {
    if (alerts.contains(element)) element.remove();
    if (item.application_id && !stopped) {
      const application = await openApplication(item.application_id);
      if (application && !stopped) {
        await markSeen(item.application_id, application.status_changed_at);
      }
    }
  }

  function card(item, popup) {
    const element = document.createElement('article');
    element.className = 'hn-card';
    element.dataset.read = String(Boolean(item.read_at) && !highlighted.has(item.id) && item.read_at !== readAt);
    element.dataset.id = String(item.id);
    const body = document.createElement('button');
    body.type = 'button';
    const title = document.createElement('strong');
    const text = document.createElement('span');
    const date = document.createElement('time');
    title.textContent = item.title;
    text.textContent = item.text;
    date.dateTime = item.created_at;
    date.textContent = time.format(new Date(item.created_at));
    body.append(title, text, date);
    body.onclick = () => run(() => activate(item, element));
    element.append(body);
    const close = document.createElement('button');
    close.type = 'button';
    close.className = 'hn-dismiss';
    close.setAttribute('aria-label', popup ? 'Закрыть' : 'Скрыть из истории');
    close.textContent = '×';
    close.onclick = popup ? () => element.remove() : () => run(async () => {
      await request('/notifications/' + item.id + '/dismiss', 'PATCH');
      alerts.querySelector('[data-id="' + item.id + '"]')?.remove();
      await refresh();
    });
    element.append(close);
    return element;
  }

  function connect() {
    if (stopped) return;
    stream = new EventSource('/api/notifications/stream');
    stream.addEventListener('ready', () => {
      run(refresh);
    });
    stream.addEventListener('notification', event => {
      const item = JSON.parse(event.data);
      if (stopped || item.user_id !== userId || item.id <= lastShown) return;
      lastShown = item.id;
      if (!item.read_at && item.application_id) {
        alerts.prepend(card(item, true));
      }
      run(refresh);
    });
    stream.onerror = () => {
      if (stopped || stream.readyState !== EventSource.CLOSED) return;
      retry = setTimeout(async () => {
        try {
          const user = await request('/me');
          if (user.id === userId) connect();
          else disconnect();
        } catch (error) {
          onError(error);
          if (!stopped) retry = setTimeout(connect, 5000);
        }
      }, 3000);
    };
  }

  function disconnect() {
    stopped = true;
    clearTimeout(retry);
    stream.close();
    alerts.replaceChildren();
    history.replaceChildren();
    for (const dot of Object.values(indicators)) dot.hidden = true;
  }

  connect();
  return { disconnect, refresh, markSeen, openHistory, closeHistory };
}
