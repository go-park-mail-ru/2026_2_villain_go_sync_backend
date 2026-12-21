BEGIN;

ALTER TABLE notification
    ADD COLUMN read_at TIMESTAMPTZ,
    ADD COLUMN status_history_id BIGINT REFERENCES application_status_history (status_history_id) ON DELETE SET NULL,
    ADD CONSTRAINT notification_event_unique UNIQUE (status_history_id, topic_id);

UPDATE notification SET read_at = updated_at WHERE is_read;
ALTER TABLE notification ADD CONSTRAINT notification_read_check CHECK (is_read = (read_at IS NOT NULL));

ALTER TABLE application_status_history ADD COLUMN seen_at TIMESTAMPTZ;

CREATE INDEX notification_recipient_page ON notification (user_id, created_at DESC, notification_id DESC);
CREATE INDEX notification_recipient_stream ON notification (user_id, notification_id);
CREATE INDEX notification_unread ON notification (user_id) WHERE read_at IS NULL;
CREATE INDEX application_history_order ON application_status_history (application_id, changed_at DESC, status_history_id DESC);
CREATE INDEX application_by_seeker ON application (seeker_id, application_id);
CREATE INDEX vacancy_by_employer ON vacancy (employer_id, vacancy_id);

UPDATE application_status_history h
SET seen_at = CURRENT_TIMESTAMP
WHERE status <> 'created' OR EXISTS (
    SELECT 1 FROM application_status_history other
    WHERE other.application_id = h.application_id AND other.status <> 'created'
);

INSERT INTO notification_topic (code, title, body_template) VALUES
    ('application_created', 'Новый отклик', 'На вакансию «{vacancy}» поступил новый отклик.'),
    ('application_viewed', 'Отклик просмотрен', 'Работодатель просмотрел ваш отклик на вакансию «{vacancy}».'),
    ('application_interview', 'Приглашение на собеседование', 'Вас пригласили на собеседование по вакансии «{vacancy}».'),
    ('application_offer', 'Отклик принят', 'Работодатель принял ваш отклик на вакансию «{vacancy}».'),
    ('application_rejected', 'Отклик отклонён', 'Работодатель отклонил ваш отклик на вакансию «{vacancy}».'),
    ('vacancy_unavailable', 'Вакансия недоступна', 'Вакансия «{vacancy}», на которую вы откликались, больше недоступна.')
ON CONFLICT (code) DO NOTHING;

CREATE FUNCTION enqueue_notification(recipient BIGINT, event_code TEXT, vacancy_title TEXT, event_id BIGINT)
RETURNS VOID LANGUAGE plpgsql
SET search_path = pg_catalog, public, pg_temp
AS $$
DECLARE
    topic notification_topic%ROWTYPE;
BEGIN
    SELECT * INTO STRICT topic FROM notification_topic WHERE code = event_code;
    PERFORM pg_advisory_xact_lock(hashtextextended('notification:' || recipient, 0));
    INSERT INTO notification (user_id, topic_id, rendered_text, status_history_id, created_at)
    VALUES (recipient, topic.topic_id, replace(topic.body_template, '{vacancy}', vacancy_title), event_id, clock_timestamp())
    ON CONFLICT (status_history_id, topic_id) DO NOTHING;
    PERFORM pg_notify('hirenoon_notifications', recipient::text);
END;
$$;

REVOKE EXECUTE ON FUNCTION enqueue_notification(BIGINT, TEXT, TEXT, BIGINT) FROM PUBLIC;

CREATE FUNCTION notify_application_event() RETURNS TRIGGER
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $$
DECLARE
    event_code TEXT;
    event_id BIGINT := NEW.status_history_id;
    previous_status TEXT;
    recipient BIGINT;
    vacancy_title TEXT;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        PERFORM pg_notify('hirenoon_notifications', v.employer_id::text)
        FROM application a JOIN vacancy v ON v.vacancy_id = a.vacancy_id
        WHERE a.application_id = NEW.application_id;
        IF EXISTS (SELECT 1 FROM application_status_history
                   WHERE application_id = NEW.application_id AND status <> 'created') THEN
            RETURN NULL;
        END IF;
        event_code := 'application_viewed';
    ELSE
        SELECT status INTO previous_status
        FROM application_status_history
        WHERE application_id = NEW.application_id
          AND (changed_at, status_history_id) < (NEW.changed_at, NEW.status_history_id)
        ORDER BY changed_at DESC, status_history_id DESC LIMIT 1;

        IF previous_status = NEW.status THEN
            RETURN NULL;
        END IF;

        IF NEW.status <> 'created' THEN
            UPDATE application_status_history SET seen_at = statement_timestamp()
            WHERE application_id = NEW.application_id AND status = 'created' AND seen_at IS NULL;
        END IF;

        IF NEW.status = 'reviewing' THEN
            event_code := 'application_viewed';
            SELECT status_history_id INTO event_id FROM application_status_history
            WHERE application_id = NEW.application_id AND status = 'created'
            ORDER BY status_history_id LIMIT 1;
        ELSE
            event_code := 'application_' || NEW.status;
        END IF;
    END IF;

    SELECT CASE WHEN event_code = 'application_created' THEN v.employer_id ELSE a.seeker_id END, vh.title
    INTO STRICT recipient, vacancy_title
    FROM application a
    JOIN vacancy v ON v.vacancy_id = a.vacancy_id
    JOIN vacancy_history vh ON vh.vacancy_id = a.vacancy_id AND vh.version = a.vacancy_version
    WHERE a.application_id = NEW.application_id;

    PERFORM enqueue_notification(recipient, event_code, vacancy_title, COALESCE(event_id, NEW.status_history_id));
    RETURN NULL;
END;
$$;

CREATE TRIGGER application_status_notification AFTER INSERT ON application_status_history
FOR EACH ROW EXECUTE FUNCTION notify_application_event();

CREATE TRIGGER application_view_notification AFTER UPDATE OF seen_at ON application_status_history
FOR EACH ROW WHEN (NEW.status = 'created' AND OLD.seen_at IS NULL AND NEW.seen_at IS NOT NULL)
EXECUTE FUNCTION notify_application_event();

CREATE FUNCTION notify_vacancy_removal() RETURNS TRIGGER
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $$
DECLARE
    applicant RECORD;
BEGIN
    FOR applicant IN
        SELECT a.seeker_id, vh.title
        FROM application a
        JOIN vacancy_history vh ON vh.vacancy_id = a.vacancy_id AND vh.version = a.vacancy_version
        WHERE a.vacancy_id = OLD.vacancy_id
        ORDER BY a.seeker_id
    LOOP
        PERFORM enqueue_notification(applicant.seeker_id, 'vacancy_unavailable', applicant.title, NULL);
    END LOOP;
    PERFORM pg_notify('hirenoon_notifications', OLD.employer_id::text);
    RETURN OLD;
END;
$$;

CREATE TRIGGER vacancy_removal_notification BEFORE DELETE ON vacancy
FOR EACH ROW EXECUTE FUNCTION notify_vacancy_removal();

REVOKE EXECUTE ON FUNCTION notify_application_event(), notify_vacancy_removal() FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'hirenoon_application') THEN
        GRANT SELECT, UPDATE (read_at, is_read, updated_at) ON notification TO hirenoon_application;
        GRANT SELECT ON notification_topic TO hirenoon_application;
        GRANT UPDATE (seen_at) ON application_status_history TO hirenoon_application;
    END IF;
END;
$$;

COMMIT;
