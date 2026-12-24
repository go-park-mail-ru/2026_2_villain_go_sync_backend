--
-- PostgreSQL database dump
--

\restrict ib7AiWPoh11YEQeasammV4zSVTeU1wxaqhdxqDe9FC6djjSUdO2Tpc17Bu0zTyU

-- Dumped from database version 17.11
-- Dumped by pg_dump version 17.11

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: pg_stat_statements; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS pg_stat_statements WITH SCHEMA public;


--
-- Name: EXTENSION pg_stat_statements; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON EXTENSION pg_stat_statements IS 'track planning and execution statistics of all SQL statements executed';


--
-- Name: application_guard_resume_snapshot(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.application_guard_resume_snapshot() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    candidate application_resume_snapshot%ROWTYPE;
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF NOT EXISTS (
            SELECT 1 FROM application WHERE application_id = OLD.application_id
        ) THEN
            RETURN OLD;
        END IF;
    END IF;

    IF TG_OP <> 'UPDATE' THEN
        RAISE EXCEPTION 'Application resume snapshots cannot be removed'
            USING ERRCODE = '23514';
    END IF;

    candidate := NEW;
    IF NEW.is_sealed AND NOT OLD.is_sealed THEN
        candidate.is_sealed := OLD.is_sealed;
    END IF;

    IF NEW.source_resume_id IS NULL
       AND OLD.source_resume_id IS NOT NULL
       AND NOT EXISTS (
           SELECT 1 FROM resume WHERE resume_id = OLD.source_resume_id
       ) THEN
        candidate.source_resume_id := OLD.source_resume_id;
    END IF;

    IF candidate IS DISTINCT FROM OLD THEN
        RAISE EXCEPTION 'Application resume snapshots cannot be changed'
            USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;


--
-- Name: application_guard_snapshot_item(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.application_guard_snapshot_item() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        PERFORM 1
           FROM application_resume_snapshot
          WHERE application_id = NEW.application_id
            AND NOT is_sealed
            FOR SHARE;
        IF FOUND THEN
            RETURN NEW;
        END IF;
    ELSIF TG_OP = 'DELETE' THEN
        IF NOT EXISTS (
            SELECT 1 FROM application_resume_snapshot WHERE application_id = OLD.application_id
        ) THEN
            RETURN OLD;
        END IF;
    END IF;

    RAISE EXCEPTION 'Application resume snapshot items can only be inserted before sealing'
        USING ERRCODE = '23514';
END;
$$;


--
-- Name: application_prevent_delete(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.application_prevent_delete() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM vacancy WHERE vacancy_id = OLD.vacancy_id) THEN
        RAISE EXCEPTION 'Applications can only be deleted with their vacancy'
            USING ERRCODE = '23514';
    END IF;
    RETURN OLD;
END;
$$;


--
-- Name: application_prevent_identity_change(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.application_prevent_identity_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NEW.vacancy_id IS DISTINCT FROM OLD.vacancy_id
       OR NEW.vacancy_version IS DISTINCT FROM OLD.vacancy_version
       OR NEW.seeker_id IS DISTINCT FROM OLD.seeker_id THEN
        RAISE EXCEPTION 'Application identity cannot be changed'
            USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;


--
-- Name: application_require_snapshot(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.application_require_snapshot() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
          FROM application_resume_snapshot
         WHERE application_id = NEW.application_id
           AND is_sealed
    ) THEN
        RAISE EXCEPTION 'Application % must have a sealed resume snapshot', NEW.application_id
            USING ERRCODE = '23514';
    END IF;
    RETURN NULL;
END;
$$;


--
-- Name: check_app_user_role_change(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.check_app_user_role_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF
NEW.role = 'employer'
       AND EXISTS (
           SELECT 1
           FROM seeker_profile
           WHERE user_id = NEW.user_id
       )
    THEN
        RAISE EXCEPTION 'user % already has seeker profile', NEW.user_id;
END IF;

    IF
NEW.role = 'seeker'
       AND EXISTS (
           SELECT 1
           FROM employer_profile
           WHERE user_id = NEW.user_id
       )
    THEN
        RAISE EXCEPTION 'user % already has employer profile', NEW.user_id;
END IF;

RETURN NEW;
END;
$$;


--
-- Name: check_message_sender(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.check_message_sender() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM chat c
        JOIN application a ON a.application_id = c.application_id
        JOIN vacancy v ON v.vacancy_id = a.vacancy_id
        WHERE c.chat_id = NEW.chat_id
          AND NEW.sender_id IN (v.employer_id, a.seeker_id)
    ) THEN
        RAISE EXCEPTION 'user % is not a participant of chat %',
            NEW.sender_id, NEW.chat_id
            USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;


--
-- Name: check_profile_role(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.check_profile_role() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF
NOT EXISTS (
        SELECT 1
        FROM app_user
        WHERE user_id = NEW.user_id
          AND role = TG_ARGV[0]
    ) THEN
        RAISE EXCEPTION 'user % must have role %', NEW.user_id, TG_ARGV[0];
END IF;

RETURN NEW;
END;
$$;


--
-- Name: create_application(bigint, integer, bigint, bigint, text); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.create_application(p_vacancy_id bigint, p_vacancy_version integer, p_resume_id bigint, p_seeker_id bigint, p_cover_letter text) RETURNS TABLE(new_application_id bigint, created_on timestamp with time zone, updated_on timestamp with time zone)
    LANGUAGE plpgsql
    AS $$
DECLARE
    created_application_id BIGINT;
    created_application_at TIMESTAMPTZ;
    updated_application_at TIMESTAMPTZ;
BEGIN
    PERFORM 1
    FROM resume r
    WHERE r.resume_id = p_resume_id
      AND r.seeker_id = p_seeker_id
      AND r.deleted_at IS NULL
    FOR UPDATE;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'Resume does not exist or belongs to another seeker'
            USING ERRCODE = '23503';
    END IF;

    PERFORM 1
    FROM vacancy v
    WHERE v.vacancy_id = p_vacancy_id
    FOR SHARE;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'Vacancy does not exist'
            USING ERRCODE = '23503';
    END IF;

    PERFORM 1
    FROM vacancy_history h
    WHERE h.vacancy_id = p_vacancy_id
      AND h.version = p_vacancy_version
      AND h.version = (
          SELECT MAX(h2.version)
          FROM vacancy_history h2
          WHERE h2.vacancy_id = p_vacancy_id
      );

    IF NOT FOUND THEN
        RAISE EXCEPTION 'Vacancy version is not current'
            USING ERRCODE = '23514';
    END IF;

    INSERT INTO application (vacancy_id, vacancy_version, seeker_id, cover_letter)
    VALUES (p_vacancy_id, p_vacancy_version, p_seeker_id, p_cover_letter)
    RETURNING application_id, created_at, updated_at
    INTO created_application_id, created_application_at, updated_application_at;

    INSERT INTO application_resume_snapshot (
        application_id, source_resume_id, title, description,
        legacy_experience_text, legacy_education_text, target_position,
        city, employment_type, work_format, work_schedule,
        salary_from, portfolio_url, languages
    )
    SELECT created_application_id, r.resume_id, r.title, r.description,
           l.experience_text, l.education_text, r.target_position,
           r.city, r.employment_type, r.work_format, r.work_schedule,
           r.salary_from, r.portfolio_url, r.languages
    FROM resume r
    LEFT JOIN resume_legacy_content l ON l.resume_id = r.resume_id
    WHERE r.resume_id = p_resume_id;

    INSERT INTO application_snapshot_experience (
        application_id, position, company_name, position_title,
        started_on, ended_on, is_current, achievements
    )
    SELECT created_application_id, position, company_name, position_title,
           started_on, ended_on, is_current, achievements
    FROM resume_experience
    WHERE resume_id = p_resume_id;

    INSERT INTO application_snapshot_education (
        application_id, position, record_type, institution, completion_year, specialization
    )
    SELECT created_application_id, position, record_type, institution,
           completion_year, specialization
    FROM resume_education
    WHERE resume_id = p_resume_id;

    INSERT INTO application_snapshot_skill (application_id, position, name)
    SELECT created_application_id, position, name
    FROM resume_skill
    WHERE resume_id = p_resume_id;

    INSERT INTO application_snapshot_project (application_id, position, title, url, description)
    SELECT created_application_id, position, title, url, description
    FROM resume_project
    WHERE resume_id = p_resume_id;

    INSERT INTO application_snapshot_category (application_id, category_name)
    SELECT created_application_id, c.name
    FROM resume_category rc
    JOIN category c ON c.category_id = rc.category_id
    WHERE rc.resume_id = p_resume_id;

    UPDATE application_resume_snapshot
       SET is_sealed = TRUE
     WHERE application_id = created_application_id;

    INSERT INTO application_status_history (application_id, status)
    VALUES (created_application_id, 'created');

    RETURN QUERY SELECT created_application_id, created_application_at, updated_application_at;
END;
$$;


--
-- Name: enqueue_notification(bigint, text, text, bigint); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.enqueue_notification(recipient bigint, event_code text, vacancy_title text, event_id bigint) RETURNS void
    LANGUAGE plpgsql
    SET search_path TO 'pg_catalog', 'public', 'pg_temp'
    AS $$
BEGIN
    INSERT INTO application_event_outbox (recipient_id, code, vacancy_title, status_history_id)
    VALUES (recipient, event_code, vacancy_title, event_id);
END;
$$;


--
-- Name: notify_application_event(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.notify_application_event() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'pg_catalog', 'public', 'pg_temp'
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


--
-- Name: notify_vacancy_removal(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.notify_vacancy_removal() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'pg_catalog', 'public', 'pg_temp'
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


--
-- Name: resume_lock_related_change(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.resume_lock_related_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    old_resume_id BIGINT;
    new_resume_id BIGINT;
BEGIN
    IF TG_OP <> 'INSERT' THEN
        old_resume_id := OLD.resume_id;
    END IF;
    IF TG_OP <> 'DELETE' THEN
        new_resume_id := NEW.resume_id;
    END IF;
    PERFORM 1
    FROM resume r
    WHERE r.resume_id = old_resume_id OR r.resume_id = new_resume_id
    ORDER BY r.resume_id
    FOR UPDATE;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;


--
-- Name: signal_notification(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.signal_notification() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path TO 'pg_catalog', 'public', 'pg_temp'
    AS $$
BEGIN
    PERFORM pg_notify('hirenoon_notifications', NEW.user_id::text);
    RETURN NULL;
END;
$$;


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: app_user; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.app_user (
    user_id bigint NOT NULL,
    email text NOT NULL,
    password_hash text NOT NULL,
    role text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT app_user_role_check CHECK ((role = ANY (ARRAY['employer'::text, 'seeker'::text])))
);


--
-- Name: app_user_user_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.app_user ALTER COLUMN user_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.app_user_user_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: application; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.application (
    application_id bigint NOT NULL,
    vacancy_id bigint NOT NULL,
    vacancy_version integer NOT NULL,
    cover_letter text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    seeker_id bigint NOT NULL
);


--
-- Name: application_application_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.application ALTER COLUMN application_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.application_application_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: application_event_outbox; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.application_event_outbox (
    event_id bigint NOT NULL,
    recipient_id bigint NOT NULL,
    code text NOT NULL,
    vacancy_title text NOT NULL,
    status_history_id bigint,
    occurred_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL
);


--
-- Name: application_event_outbox_event_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.application_event_outbox ALTER COLUMN event_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.application_event_outbox_event_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: application_note; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.application_note (
    note_id bigint NOT NULL,
    application_id bigint NOT NULL,
    author_id bigint,
    body text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT application_note_body_check CHECK ((length(btrim(body)) > 0))
);


--
-- Name: application_note_note_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.application_note ALTER COLUMN note_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.application_note_note_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: application_resume_snapshot; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.application_resume_snapshot (
    application_id bigint NOT NULL,
    source_resume_id bigint,
    title text NOT NULL,
    description text,
    legacy_experience_text text,
    legacy_education_text text,
    target_position text,
    city text,
    employment_type text,
    work_format text,
    work_schedule text,
    salary_from numeric(12,2),
    portfolio_url text,
    languages text,
    captured_at timestamp with time zone DEFAULT now() NOT NULL,
    is_reconstructed boolean DEFAULT false NOT NULL,
    is_sealed boolean DEFAULT false NOT NULL
);


--
-- Name: application_snapshot_category; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.application_snapshot_category (
    application_id bigint NOT NULL,
    category_name text NOT NULL,
    CONSTRAINT application_snapshot_category_category_name_check CHECK ((length(btrim(category_name)) > 0))
);


--
-- Name: application_snapshot_education; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.application_snapshot_education (
    application_id bigint NOT NULL,
    "position" smallint NOT NULL,
    record_type text,
    institution text,
    completion_year smallint,
    specialization text,
    CONSTRAINT application_snapshot_education_position_check CHECK ((("position" >= 1) AND ("position" <= 10)))
);


--
-- Name: application_snapshot_experience; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.application_snapshot_experience (
    application_id bigint NOT NULL,
    "position" smallint NOT NULL,
    company_name text,
    position_title text,
    started_on date,
    ended_on date,
    is_current boolean DEFAULT false NOT NULL,
    achievements text,
    CONSTRAINT application_snapshot_experience_dates_check CHECK ((((started_on IS NULL) OR (ended_on IS NULL) OR (ended_on >= started_on)) AND ((NOT is_current) OR (ended_on IS NULL)))),
    CONSTRAINT application_snapshot_experience_position_check CHECK ((("position" >= 1) AND ("position" <= 10)))
);


--
-- Name: application_snapshot_project; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.application_snapshot_project (
    application_id bigint NOT NULL,
    "position" smallint NOT NULL,
    title text,
    url text,
    description text,
    CONSTRAINT application_snapshot_project_position_check CHECK ((("position" >= 1) AND ("position" <= 5)))
);


--
-- Name: application_snapshot_skill; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.application_snapshot_skill (
    application_id bigint NOT NULL,
    "position" integer NOT NULL,
    name text NOT NULL,
    CONSTRAINT application_snapshot_skill_name_check CHECK ((length(btrim(name)) > 0)),
    CONSTRAINT application_snapshot_skill_position_check CHECK (("position" > 0))
);


--
-- Name: application_status_history; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.application_status_history (
    status_history_id bigint NOT NULL,
    application_id bigint NOT NULL,
    status text NOT NULL,
    comment text,
    changed_at timestamp with time zone DEFAULT now() NOT NULL,
    reason_code text,
    changed_by bigint,
    seen_at timestamp with time zone,
    CONSTRAINT application_rejection_code_check CHECK (((reason_code IS NULL) OR (reason_code = ANY (ARRAY['insufficient_experience'::text, 'skills_mismatch'::text, 'salary_mismatch'::text, 'work_format_mismatch'::text, 'location_mismatch'::text, 'candidate_declined'::text, 'other'::text])))),
    CONSTRAINT application_rejection_status_check CHECK (((reason_code IS NULL) OR (status = 'rejected'::text))),
    CONSTRAINT application_status_history_status_check CHECK ((status = ANY (ARRAY['created'::text, 'reviewing'::text, 'interview'::text, 'offer'::text, 'rejected'::text])))
);


--
-- Name: application_status_history_status_history_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.application_status_history ALTER COLUMN status_history_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.application_status_history_status_history_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: category; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.category (
    category_id bigint NOT NULL,
    name text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: category_category_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.category ALTER COLUMN category_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.category_category_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: chat; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.chat (
    chat_id bigint NOT NULL,
    application_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: chat_chat_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.chat ALTER COLUMN chat_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.chat_chat_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: employer_culture; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.employer_culture (
    culture_id bigint NOT NULL,
    employer_id bigint NOT NULL,
    title text,
    short_description text,
    description text,
    "position" smallint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT employer_culture_position_check CHECK ((("position" >= 1) AND ("position" <= 2)))
);


--
-- Name: employer_culture_culture_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.employer_culture ALTER COLUMN culture_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.employer_culture_culture_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: employer_profile; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.employer_profile (
    user_id bigint NOT NULL,
    company_name text NOT NULL,
    description text,
    website text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    logo_key text,
    industry text,
    team_size text,
    main_city text,
    benefits text,
    hiring_email text,
    office_address text
);


--
-- Name: employer_technology; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.employer_technology (
    technology_id bigint NOT NULL,
    employer_id bigint NOT NULL,
    name text NOT NULL,
    "position" integer NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT employer_technology_name_check CHECK ((length(btrim(name)) > 0)),
    CONSTRAINT employer_technology_position_check CHECK (("position" > 0))
);


--
-- Name: employer_technology_technology_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.employer_technology ALTER COLUMN technology_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.employer_technology_technology_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: favorite_vacancy; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.favorite_vacancy (
    user_id bigint NOT NULL,
    vacancy_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: message; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.message (
    message_id bigint NOT NULL,
    chat_id bigint NOT NULL,
    sender_id bigint NOT NULL,
    body text NOT NULL,
    is_read boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: message_message_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.message ALTER COLUMN message_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.message_message_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: notification; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notification (
    notification_id bigint NOT NULL,
    user_id bigint NOT NULL,
    topic_id bigint NOT NULL,
    rendered_text text NOT NULL,
    is_read boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    read_at timestamp with time zone,
    status_history_id bigint,
    event_id bigint,
    dismissed_at timestamp with time zone,
    application_id bigint,
    vacancy_id bigint,
    CONSTRAINT notification_read_check CHECK ((is_read = (read_at IS NOT NULL)))
);


--
-- Name: notification_notification_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.notification ALTER COLUMN notification_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.notification_notification_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: notification_topic; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notification_topic (
    topic_id bigint NOT NULL,
    code text NOT NULL,
    title text NOT NULL,
    body_template text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: notification_topic_topic_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.notification_topic ALTER COLUMN topic_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.notification_topic_topic_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: pdf_document; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.pdf_document (
    document_id bigint NOT NULL,
    resume_id bigint NOT NULL,
    file_path text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: pdf_document_document_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.pdf_document ALTER COLUMN document_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.pdf_document_document_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: resume; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.resume (
    resume_id bigint NOT NULL,
    seeker_id bigint NOT NULL,
    title text NOT NULL,
    description text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    target_position text,
    city text,
    employment_type text,
    work_format text,
    work_schedule text,
    salary_from numeric(12,2),
    portfolio_url text,
    languages text,
    CONSTRAINT resume_employment_type_check CHECK (((employment_type IS NULL) OR (employment_type = ANY (ARRAY['full'::text, 'part'::text])))),
    CONSTRAINT resume_salary_from_check CHECK (((salary_from IS NULL) OR (salary_from >= (0)::numeric))),
    CONSTRAINT resume_work_format_check CHECK (((work_format IS NULL) OR (work_format = ANY (ARRAY['office'::text, 'hybrid'::text, 'remote'::text])))),
    CONSTRAINT resume_work_schedule_check CHECK (((work_schedule IS NULL) OR (work_schedule = ANY (ARRAY['5_2'::text, '2_2'::text, 'flexible'::text, 'shift'::text]))))
);


--
-- Name: resume_category; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.resume_category (
    resume_id bigint NOT NULL,
    category_id bigint NOT NULL
);


--
-- Name: resume_education; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.resume_education (
    education_id bigint NOT NULL,
    resume_id bigint NOT NULL,
    record_type text,
    institution text,
    completion_year smallint,
    specialization text,
    "position" smallint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT resume_education_position_check CHECK ((("position" >= 1) AND ("position" <= 10)))
);


--
-- Name: resume_education_education_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.resume_education ALTER COLUMN education_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.resume_education_education_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: resume_experience; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.resume_experience (
    experience_id bigint NOT NULL,
    resume_id bigint NOT NULL,
    company_name text,
    position_title text,
    started_on date,
    ended_on date,
    is_current boolean DEFAULT false NOT NULL,
    achievements text,
    "position" smallint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT resume_experience_dates_check CHECK ((((started_on IS NULL) OR (ended_on IS NULL) OR (ended_on >= started_on)) AND ((NOT is_current) OR (ended_on IS NULL)))),
    CONSTRAINT resume_experience_position_check CHECK ((("position" >= 1) AND ("position" <= 10)))
);


--
-- Name: resume_experience_experience_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.resume_experience ALTER COLUMN experience_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.resume_experience_experience_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: resume_legacy_content; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.resume_legacy_content (
    resume_id bigint NOT NULL,
    experience_text text,
    education_text text,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: resume_project; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.resume_project (
    project_id bigint NOT NULL,
    resume_id bigint NOT NULL,
    title text,
    url text,
    description text,
    "position" smallint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT resume_project_not_empty_check CHECK (((length(btrim(COALESCE(title, ''::text))) > 0) OR (length(btrim(COALESCE(url, ''::text))) > 0) OR (length(btrim(COALESCE(description, ''::text))) > 0))),
    CONSTRAINT resume_project_position_check CHECK ((("position" >= 1) AND ("position" <= 5)))
);


--
-- Name: resume_project_project_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.resume_project ALTER COLUMN project_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.resume_project_project_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: resume_resume_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.resume ALTER COLUMN resume_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.resume_resume_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: resume_skill; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.resume_skill (
    skill_id bigint NOT NULL,
    resume_id bigint NOT NULL,
    name text NOT NULL,
    "position" integer NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT resume_skill_name_check CHECK ((length(btrim(name)) > 0)),
    CONSTRAINT resume_skill_position_check CHECK (("position" > 0))
);


--
-- Name: resume_skill_skill_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.resume_skill ALTER COLUMN skill_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.resume_skill_skill_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: schema_migrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.schema_migrations (
    version bigint NOT NULL,
    dirty boolean NOT NULL
);


--
-- Name: seeker_education; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.seeker_education (
    education_id bigint NOT NULL,
    seeker_id bigint NOT NULL,
    record_type text,
    institution text,
    completion_year smallint,
    specialization text,
    "position" smallint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT seeker_education_position_check CHECK ((("position" >= 1) AND ("position" <= 10)))
);


--
-- Name: seeker_education_education_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.seeker_education ALTER COLUMN education_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.seeker_education_education_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: seeker_experience; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.seeker_experience (
    experience_id bigint NOT NULL,
    seeker_id bigint NOT NULL,
    company_name text NOT NULL,
    position_title text NOT NULL,
    started_on date,
    ended_on date,
    is_current boolean DEFAULT false NOT NULL,
    achievements text,
    "position" smallint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT seeker_experience_company_name_check CHECK ((length(btrim(company_name)) > 0)),
    CONSTRAINT seeker_experience_dates_check CHECK ((((started_on IS NULL) OR (ended_on IS NULL) OR (ended_on >= started_on)) AND ((NOT is_current) OR (ended_on IS NULL)))),
    CONSTRAINT seeker_experience_position_check CHECK ((("position" >= 1) AND ("position" <= 10))),
    CONSTRAINT seeker_experience_position_title_check CHECK ((length(btrim(position_title)) > 0))
);


--
-- Name: seeker_experience_experience_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.seeker_experience ALTER COLUMN experience_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.seeker_experience_experience_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: seeker_profile; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.seeker_profile (
    user_id bigint NOT NULL,
    first_name text,
    last_name text,
    phone text,
    about text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    avatar_key text,
    city text,
    messenger text,
    contact_email text,
    preferred_position text,
    preferred_cities text,
    work_format text,
    CONSTRAINT seeker_profile_work_format_check CHECK (((work_format IS NULL) OR (work_format = ANY (ARRAY['office'::text, 'hybrid'::text, 'remote'::text]))))
);


--
-- Name: seeker_project; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.seeker_project (
    project_id bigint NOT NULL,
    seeker_id bigint NOT NULL,
    title text,
    url text,
    description text,
    "position" smallint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT seeker_project_not_empty_check CHECK (((length(btrim(COALESCE(title, ''::text))) > 0) OR (length(btrim(COALESCE(url, ''::text))) > 0) OR (length(btrim(COALESCE(description, ''::text))) > 0))),
    CONSTRAINT seeker_project_position_check CHECK ((("position" >= 1) AND ("position" <= 5)))
);


--
-- Name: seeker_project_project_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.seeker_project ALTER COLUMN project_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.seeker_project_project_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: seeker_skill; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.seeker_skill (
    skill_id bigint NOT NULL,
    seeker_id bigint NOT NULL,
    name text NOT NULL,
    "position" integer NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT seeker_skill_name_check CHECK ((length(btrim(name)) > 0)),
    CONSTRAINT seeker_skill_position_check CHECK (("position" > 0))
);


--
-- Name: seeker_skill_skill_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.seeker_skill ALTER COLUMN skill_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.seeker_skill_skill_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: vacancy; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.vacancy (
    vacancy_id bigint NOT NULL,
    employer_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    apply_until date,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: vacancy_category; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.vacancy_category (
    vacancy_id bigint NOT NULL,
    category_id bigint NOT NULL
);


--
-- Name: vacancy_history; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.vacancy_history (
    vacancy_id bigint NOT NULL,
    version integer NOT NULL,
    title text NOT NULL,
    description text,
    salary_from numeric(12,2),
    salary_to numeric(12,2),
    changed_at timestamp with time zone DEFAULT now() NOT NULL,
    currency text DEFAULT 'RUB'::text NOT NULL,
    responsibilities text,
    requirements text,
    offer text,
    experience_level text,
    employment_type text,
    work_format text,
    work_schedule text,
    work_hours text,
    city text,
    office_address text,
    CONSTRAINT vacancy_currency_allowed CHECK ((currency = ANY (ARRAY['RUB'::text, 'USD'::text, 'EUR'::text]))),
    CONSTRAINT vacancy_history_employment_type_check CHECK (((employment_type IS NULL) OR (employment_type = ANY (ARRAY['full'::text, 'part'::text])))),
    CONSTRAINT vacancy_history_experience_level_check CHECK (((experience_level IS NULL) OR (experience_level = ANY (ARRAY['no_experience'::text, '1_3'::text, '3_6'::text, '6_plus'::text])))),
    CONSTRAINT vacancy_history_version_check CHECK ((version > 0)),
    CONSTRAINT vacancy_history_work_format_check CHECK (((work_format IS NULL) OR (work_format = ANY (ARRAY['office'::text, 'hybrid'::text, 'remote'::text])))),
    CONSTRAINT vacancy_history_work_schedule_check CHECK (((work_schedule IS NULL) OR (work_schedule = ANY (ARRAY['5_2'::text, '2_2'::text, 'flexible'::text, 'shift'::text])))),
    CONSTRAINT vacancy_salary_from_nonnegative CHECK (((salary_from IS NULL) OR (salary_from >= (0)::numeric))),
    CONSTRAINT vacancy_salary_range CHECK (((salary_from IS NULL) OR (salary_to IS NULL) OR (salary_from <= salary_to))),
    CONSTRAINT vacancy_salary_to_nonnegative CHECK (((salary_to IS NULL) OR (salary_to >= (0)::numeric)))
);


--
-- Name: vacancy_note; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.vacancy_note (
    user_id bigint NOT NULL,
    vacancy_id bigint NOT NULL,
    body text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT vacancy_note_body_check CHECK ((length(btrim(body)) > 0))
);


--
-- Name: vacancy_vacancy_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.vacancy ALTER COLUMN vacancy_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.vacancy_vacancy_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: vacancy_version_skill; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.vacancy_version_skill (
    skill_id bigint NOT NULL,
    vacancy_id bigint NOT NULL,
    version integer NOT NULL,
    name text NOT NULL,
    "position" integer NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT vacancy_version_skill_name_check CHECK ((length(btrim(name)) > 0)),
    CONSTRAINT vacancy_version_skill_position_check CHECK (("position" > 0))
);


--
-- Name: vacancy_version_skill_skill_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.vacancy_version_skill ALTER COLUMN skill_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.vacancy_version_skill_skill_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: app_user app_user_email_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.app_user
    ADD CONSTRAINT app_user_email_key UNIQUE (email);


--
-- Name: app_user app_user_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.app_user
    ADD CONSTRAINT app_user_pkey PRIMARY KEY (user_id);


--
-- Name: application_event_outbox application_event_outbox_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_event_outbox
    ADD CONSTRAINT application_event_outbox_pkey PRIMARY KEY (event_id);


--
-- Name: application_note application_note_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_note
    ADD CONSTRAINT application_note_pkey PRIMARY KEY (note_id);


--
-- Name: application application_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application
    ADD CONSTRAINT application_pkey PRIMARY KEY (application_id);


--
-- Name: application_status_history application_rejection_required_check; Type: CHECK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE public.application_status_history
    ADD CONSTRAINT application_rejection_required_check CHECK (((status <> 'rejected'::text) OR (reason_code IS NOT NULL))) NOT VALID;


--
-- Name: application_resume_snapshot application_resume_snapshot_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_resume_snapshot
    ADD CONSTRAINT application_resume_snapshot_pkey PRIMARY KEY (application_id);


--
-- Name: application_snapshot_category application_snapshot_category_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_snapshot_category
    ADD CONSTRAINT application_snapshot_category_pkey PRIMARY KEY (application_id, category_name);


--
-- Name: application_snapshot_education application_snapshot_education_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_snapshot_education
    ADD CONSTRAINT application_snapshot_education_pkey PRIMARY KEY (application_id, "position");


--
-- Name: application_snapshot_experience application_snapshot_experience_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_snapshot_experience
    ADD CONSTRAINT application_snapshot_experience_pkey PRIMARY KEY (application_id, "position");


--
-- Name: application_snapshot_project application_snapshot_project_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_snapshot_project
    ADD CONSTRAINT application_snapshot_project_pkey PRIMARY KEY (application_id, "position");


--
-- Name: application_snapshot_skill application_snapshot_skill_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_snapshot_skill
    ADD CONSTRAINT application_snapshot_skill_pkey PRIMARY KEY (application_id, "position");


--
-- Name: application_status_history application_status_history_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_status_history
    ADD CONSTRAINT application_status_history_pkey PRIMARY KEY (status_history_id);


--
-- Name: application application_vacancy_seeker_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application
    ADD CONSTRAINT application_vacancy_seeker_unique UNIQUE (vacancy_id, seeker_id);


--
-- Name: category category_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.category
    ADD CONSTRAINT category_name_key UNIQUE (name);


--
-- Name: category category_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.category
    ADD CONSTRAINT category_pkey PRIMARY KEY (category_id);


--
-- Name: chat chat_application_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.chat
    ADD CONSTRAINT chat_application_id_key UNIQUE (application_id);


--
-- Name: chat chat_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.chat
    ADD CONSTRAINT chat_pkey PRIMARY KEY (chat_id);


--
-- Name: employer_culture employer_culture_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.employer_culture
    ADD CONSTRAINT employer_culture_pkey PRIMARY KEY (culture_id);


--
-- Name: employer_culture employer_culture_position_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.employer_culture
    ADD CONSTRAINT employer_culture_position_unique UNIQUE (employer_id, "position");


--
-- Name: employer_profile employer_profile_company_name_check; Type: CHECK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE public.employer_profile
    ADD CONSTRAINT employer_profile_company_name_check CHECK ((length(btrim(company_name)) > 0)) NOT VALID;


--
-- Name: employer_profile employer_profile_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.employer_profile
    ADD CONSTRAINT employer_profile_pkey PRIMARY KEY (user_id);


--
-- Name: employer_technology employer_technology_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.employer_technology
    ADD CONSTRAINT employer_technology_pkey PRIMARY KEY (technology_id);


--
-- Name: employer_technology employer_technology_position_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.employer_technology
    ADD CONSTRAINT employer_technology_position_unique UNIQUE (employer_id, "position");


--
-- Name: favorite_vacancy favorite_vacancy_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.favorite_vacancy
    ADD CONSTRAINT favorite_vacancy_pkey PRIMARY KEY (user_id, vacancy_id);


--
-- Name: message message_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message
    ADD CONSTRAINT message_pkey PRIMARY KEY (message_id);


--
-- Name: notification notification_event_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification
    ADD CONSTRAINT notification_event_id_key UNIQUE (event_id);


--
-- Name: notification notification_event_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification
    ADD CONSTRAINT notification_event_unique UNIQUE (status_history_id, topic_id);


--
-- Name: notification notification_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification
    ADD CONSTRAINT notification_pkey PRIMARY KEY (notification_id);


--
-- Name: notification_topic notification_topic_code_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_topic
    ADD CONSTRAINT notification_topic_code_key UNIQUE (code);


--
-- Name: notification_topic notification_topic_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_topic
    ADD CONSTRAINT notification_topic_pkey PRIMARY KEY (topic_id);


--
-- Name: pdf_document pdf_document_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pdf_document
    ADD CONSTRAINT pdf_document_pkey PRIMARY KEY (document_id);


--
-- Name: resume_category resume_category_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_category
    ADD CONSTRAINT resume_category_pkey PRIMARY KEY (resume_id, category_id);


--
-- Name: resume_education resume_education_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_education
    ADD CONSTRAINT resume_education_pkey PRIMARY KEY (education_id);


--
-- Name: resume_education resume_education_position_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_education
    ADD CONSTRAINT resume_education_position_unique UNIQUE (resume_id, "position");


--
-- Name: resume_experience resume_experience_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_experience
    ADD CONSTRAINT resume_experience_pkey PRIMARY KEY (experience_id);


--
-- Name: resume_experience resume_experience_position_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_experience
    ADD CONSTRAINT resume_experience_position_unique UNIQUE (resume_id, "position");


--
-- Name: resume_legacy_content resume_legacy_content_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_legacy_content
    ADD CONSTRAINT resume_legacy_content_pkey PRIMARY KEY (resume_id);


--
-- Name: resume resume_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume
    ADD CONSTRAINT resume_pkey PRIMARY KEY (resume_id);


--
-- Name: resume_project resume_project_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_project
    ADD CONSTRAINT resume_project_pkey PRIMARY KEY (project_id);


--
-- Name: resume_project resume_project_position_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_project
    ADD CONSTRAINT resume_project_position_unique UNIQUE (resume_id, "position");


--
-- Name: resume resume_required_fields_check; Type: CHECK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE public.resume
    ADD CONSTRAINT resume_required_fields_check CHECK (((length(btrim(title)) > 0) AND (target_position IS NOT NULL) AND (target_position ~ '[^	-    -     　]'::text))) NOT VALID;


--
-- Name: resume_skill resume_skill_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_skill
    ADD CONSTRAINT resume_skill_pkey PRIMARY KEY (skill_id);


--
-- Name: resume_skill resume_skill_position_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_skill
    ADD CONSTRAINT resume_skill_position_unique UNIQUE (resume_id, "position");


--
-- Name: schema_migrations schema_migrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.schema_migrations
    ADD CONSTRAINT schema_migrations_pkey PRIMARY KEY (version);


--
-- Name: seeker_education seeker_education_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_education
    ADD CONSTRAINT seeker_education_pkey PRIMARY KEY (education_id);


--
-- Name: seeker_education seeker_education_position_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_education
    ADD CONSTRAINT seeker_education_position_unique UNIQUE (seeker_id, "position");


--
-- Name: seeker_experience seeker_experience_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_experience
    ADD CONSTRAINT seeker_experience_pkey PRIMARY KEY (experience_id);


--
-- Name: seeker_experience seeker_experience_position_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_experience
    ADD CONSTRAINT seeker_experience_position_unique UNIQUE (seeker_id, "position");


--
-- Name: seeker_profile seeker_profile_last_name_required_check; Type: CHECK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE public.seeker_profile
    ADD CONSTRAINT seeker_profile_last_name_required_check CHECK (((last_name IS NOT NULL) AND (last_name ~ '[^	-    -     　]'::text))) NOT VALID;


--
-- Name: seeker_profile seeker_profile_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_profile
    ADD CONSTRAINT seeker_profile_pkey PRIMARY KEY (user_id);


--
-- Name: seeker_project seeker_project_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_project
    ADD CONSTRAINT seeker_project_pkey PRIMARY KEY (project_id);


--
-- Name: seeker_project seeker_project_position_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_project
    ADD CONSTRAINT seeker_project_position_unique UNIQUE (seeker_id, "position");


--
-- Name: seeker_skill seeker_skill_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_skill
    ADD CONSTRAINT seeker_skill_pkey PRIMARY KEY (skill_id);


--
-- Name: seeker_skill seeker_skill_position_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_skill
    ADD CONSTRAINT seeker_skill_position_unique UNIQUE (seeker_id, "position");


--
-- Name: vacancy_category vacancy_category_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy_category
    ADD CONSTRAINT vacancy_category_pkey PRIMARY KEY (vacancy_id, category_id);


--
-- Name: vacancy_history vacancy_history_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy_history
    ADD CONSTRAINT vacancy_history_pkey PRIMARY KEY (vacancy_id, version);


--
-- Name: vacancy_history vacancy_history_required_fields_check; Type: CHECK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE public.vacancy_history
    ADD CONSTRAINT vacancy_history_required_fields_check CHECK (((responsibilities IS NOT NULL) AND (responsibilities ~ '[^	-    -     　]'::text) AND (requirements IS NOT NULL) AND (requirements ~ '[^	-    -     　]'::text))) NOT VALID;


--
-- Name: vacancy_history vacancy_history_title_check; Type: CHECK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE public.vacancy_history
    ADD CONSTRAINT vacancy_history_title_check CHECK ((length(btrim(title)) > 0)) NOT VALID;


--
-- Name: vacancy_note vacancy_note_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy_note
    ADD CONSTRAINT vacancy_note_pkey PRIMARY KEY (user_id, vacancy_id);


--
-- Name: vacancy vacancy_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy
    ADD CONSTRAINT vacancy_pkey PRIMARY KEY (vacancy_id);


--
-- Name: vacancy_version_skill vacancy_version_skill_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy_version_skill
    ADD CONSTRAINT vacancy_version_skill_pkey PRIMARY KEY (skill_id);


--
-- Name: vacancy_version_skill vacancy_version_skill_position_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy_version_skill
    ADD CONSTRAINT vacancy_version_skill_position_unique UNIQUE (vacancy_id, version, "position");


--
-- Name: application_by_seeker; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX application_by_seeker ON public.application USING btree (seeker_id, application_id);


--
-- Name: application_history_order; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX application_history_order ON public.application_status_history USING btree (application_id, changed_at DESC, status_history_id DESC);


--
-- Name: employer_technology_name_unique_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX employer_technology_name_unique_idx ON public.employer_technology USING btree (employer_id, lower(btrim(name)));


--
-- Name: notification_recipient_page; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX notification_recipient_page ON public.notification USING btree (user_id, created_at DESC, notification_id DESC);


--
-- Name: notification_recipient_stream; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX notification_recipient_stream ON public.notification USING btree (user_id, notification_id);


--
-- Name: notification_unread; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX notification_unread ON public.notification USING btree (user_id) WHERE (read_at IS NULL);


--
-- Name: resume_skill_name_unique_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX resume_skill_name_unique_idx ON public.resume_skill USING btree (resume_id, lower(btrim(name)));


--
-- Name: seeker_skill_name_unique_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX seeker_skill_name_unique_idx ON public.seeker_skill USING btree (seeker_id, lower(btrim(name)));


--
-- Name: vacancy_by_employer; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX vacancy_by_employer ON public.vacancy USING btree (employer_id, vacancy_id);


--
-- Name: vacancy_version_skill_name_unique_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX vacancy_version_skill_name_unique_idx ON public.vacancy_version_skill USING btree (vacancy_id, version, lower(btrim(name)));


--
-- Name: app_user app_user_role_change_check; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER app_user_role_change_check BEFORE UPDATE OF role ON public.app_user FOR EACH ROW EXECUTE FUNCTION public.check_app_user_role_change();


--
-- Name: application application_delete_prohibited_trigger; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_delete_prohibited_trigger BEFORE DELETE ON public.application FOR EACH ROW EXECUTE FUNCTION public.application_prevent_delete();


--
-- Name: application application_identity_immutable_trigger; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_identity_immutable_trigger BEFORE UPDATE OF vacancy_id, vacancy_version, seeker_id ON public.application FOR EACH ROW EXECUTE FUNCTION public.application_prevent_identity_change();


--
-- Name: application_resume_snapshot application_resume_snapshot_guard; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_resume_snapshot_guard BEFORE DELETE OR UPDATE ON public.application_resume_snapshot FOR EACH ROW EXECUTE FUNCTION public.application_guard_resume_snapshot();


--
-- Name: application_resume_snapshot application_resume_snapshot_truncate_guard; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_resume_snapshot_truncate_guard BEFORE TRUNCATE ON public.application_resume_snapshot FOR EACH STATEMENT EXECUTE FUNCTION public.application_guard_resume_snapshot();


--
-- Name: application_snapshot_category application_snapshot_item_guard; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_snapshot_item_guard BEFORE INSERT OR DELETE OR UPDATE ON public.application_snapshot_category FOR EACH ROW EXECUTE FUNCTION public.application_guard_snapshot_item();


--
-- Name: application_snapshot_education application_snapshot_item_guard; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_snapshot_item_guard BEFORE INSERT OR DELETE OR UPDATE ON public.application_snapshot_education FOR EACH ROW EXECUTE FUNCTION public.application_guard_snapshot_item();


--
-- Name: application_snapshot_experience application_snapshot_item_guard; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_snapshot_item_guard BEFORE INSERT OR DELETE OR UPDATE ON public.application_snapshot_experience FOR EACH ROW EXECUTE FUNCTION public.application_guard_snapshot_item();


--
-- Name: application_snapshot_project application_snapshot_item_guard; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_snapshot_item_guard BEFORE INSERT OR DELETE OR UPDATE ON public.application_snapshot_project FOR EACH ROW EXECUTE FUNCTION public.application_guard_snapshot_item();


--
-- Name: application_snapshot_skill application_snapshot_item_guard; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_snapshot_item_guard BEFORE INSERT OR DELETE OR UPDATE ON public.application_snapshot_skill FOR EACH ROW EXECUTE FUNCTION public.application_guard_snapshot_item();


--
-- Name: application_snapshot_category application_snapshot_item_truncate_guard; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_snapshot_item_truncate_guard BEFORE TRUNCATE ON public.application_snapshot_category FOR EACH STATEMENT EXECUTE FUNCTION public.application_guard_snapshot_item();


--
-- Name: application_snapshot_education application_snapshot_item_truncate_guard; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_snapshot_item_truncate_guard BEFORE TRUNCATE ON public.application_snapshot_education FOR EACH STATEMENT EXECUTE FUNCTION public.application_guard_snapshot_item();


--
-- Name: application_snapshot_experience application_snapshot_item_truncate_guard; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_snapshot_item_truncate_guard BEFORE TRUNCATE ON public.application_snapshot_experience FOR EACH STATEMENT EXECUTE FUNCTION public.application_guard_snapshot_item();


--
-- Name: application_snapshot_project application_snapshot_item_truncate_guard; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_snapshot_item_truncate_guard BEFORE TRUNCATE ON public.application_snapshot_project FOR EACH STATEMENT EXECUTE FUNCTION public.application_guard_snapshot_item();


--
-- Name: application_snapshot_skill application_snapshot_item_truncate_guard; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_snapshot_item_truncate_guard BEFORE TRUNCATE ON public.application_snapshot_skill FOR EACH STATEMENT EXECUTE FUNCTION public.application_guard_snapshot_item();


--
-- Name: application application_snapshot_required_trigger; Type: TRIGGER; Schema: public; Owner: -
--

CREATE CONSTRAINT TRIGGER application_snapshot_required_trigger AFTER INSERT ON public.application DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.application_require_snapshot();


--
-- Name: application_status_history application_status_notification; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER application_status_notification AFTER INSERT ON public.application_status_history FOR EACH ROW EXECUTE FUNCTION public.notify_application_event();


--
-- Name: employer_profile employer_profile_role_check; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER employer_profile_role_check BEFORE INSERT OR UPDATE ON public.employer_profile FOR EACH ROW EXECUTE FUNCTION public.check_profile_role('employer');


--
-- Name: message message_sender_check; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER message_sender_check BEFORE INSERT OR UPDATE OF chat_id, sender_id ON public.message FOR EACH ROW EXECUTE FUNCTION public.check_message_sender();


--
-- Name: notification notification_changed; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER notification_changed AFTER INSERT OR UPDATE OF read_at, dismissed_at ON public.notification FOR EACH ROW EXECUTE FUNCTION public.signal_notification();


--
-- Name: resume_category resume_category_lock_trigger; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER resume_category_lock_trigger BEFORE INSERT OR DELETE OR UPDATE ON public.resume_category FOR EACH ROW EXECUTE FUNCTION public.resume_lock_related_change();


--
-- Name: resume_education resume_education_lock_trigger; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER resume_education_lock_trigger BEFORE INSERT OR DELETE OR UPDATE ON public.resume_education FOR EACH ROW EXECUTE FUNCTION public.resume_lock_related_change();


--
-- Name: resume_experience resume_experience_lock_trigger; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER resume_experience_lock_trigger BEFORE INSERT OR DELETE OR UPDATE ON public.resume_experience FOR EACH ROW EXECUTE FUNCTION public.resume_lock_related_change();


--
-- Name: resume_project resume_project_lock_trigger; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER resume_project_lock_trigger BEFORE INSERT OR DELETE OR UPDATE ON public.resume_project FOR EACH ROW EXECUTE FUNCTION public.resume_lock_related_change();


--
-- Name: resume_skill resume_skill_lock_trigger; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER resume_skill_lock_trigger BEFORE INSERT OR DELETE OR UPDATE ON public.resume_skill FOR EACH ROW EXECUTE FUNCTION public.resume_lock_related_change();


--
-- Name: seeker_profile seeker_profile_role_check; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER seeker_profile_role_check BEFORE INSERT OR UPDATE ON public.seeker_profile FOR EACH ROW EXECUTE FUNCTION public.check_profile_role('seeker');


--
-- Name: vacancy vacancy_removal_notification; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER vacancy_removal_notification BEFORE DELETE ON public.vacancy FOR EACH ROW EXECUTE FUNCTION public.notify_vacancy_removal();


--
-- Name: application_event_outbox application_event_outbox_recipient_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_event_outbox
    ADD CONSTRAINT application_event_outbox_recipient_id_fkey FOREIGN KEY (recipient_id) REFERENCES public.app_user(user_id) ON DELETE CASCADE;


--
-- Name: application_event_outbox application_event_outbox_status_history_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_event_outbox
    ADD CONSTRAINT application_event_outbox_status_history_id_fkey FOREIGN KEY (status_history_id) REFERENCES public.application_status_history(status_history_id) ON DELETE SET NULL;


--
-- Name: application_note application_note_application_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_note
    ADD CONSTRAINT application_note_application_id_fkey FOREIGN KEY (application_id) REFERENCES public.application(application_id) ON DELETE CASCADE;


--
-- Name: application_note application_note_author_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_note
    ADD CONSTRAINT application_note_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.app_user(user_id) ON DELETE SET NULL;


--
-- Name: application_resume_snapshot application_resume_snapshot_application_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_resume_snapshot
    ADD CONSTRAINT application_resume_snapshot_application_id_fkey FOREIGN KEY (application_id) REFERENCES public.application(application_id) ON DELETE CASCADE;


--
-- Name: application_resume_snapshot application_resume_snapshot_source_resume_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_resume_snapshot
    ADD CONSTRAINT application_resume_snapshot_source_resume_id_fkey FOREIGN KEY (source_resume_id) REFERENCES public.resume(resume_id) ON DELETE SET NULL;


--
-- Name: application application_seeker_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application
    ADD CONSTRAINT application_seeker_fk FOREIGN KEY (seeker_id) REFERENCES public.seeker_profile(user_id) ON DELETE RESTRICT;


--
-- Name: application_snapshot_category application_snapshot_category_application_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_snapshot_category
    ADD CONSTRAINT application_snapshot_category_application_id_fkey FOREIGN KEY (application_id) REFERENCES public.application_resume_snapshot(application_id) ON DELETE CASCADE;


--
-- Name: application_snapshot_education application_snapshot_education_application_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_snapshot_education
    ADD CONSTRAINT application_snapshot_education_application_id_fkey FOREIGN KEY (application_id) REFERENCES public.application_resume_snapshot(application_id) ON DELETE CASCADE;


--
-- Name: application_snapshot_experience application_snapshot_experience_application_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_snapshot_experience
    ADD CONSTRAINT application_snapshot_experience_application_id_fkey FOREIGN KEY (application_id) REFERENCES public.application_resume_snapshot(application_id) ON DELETE CASCADE;


--
-- Name: application_snapshot_project application_snapshot_project_application_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_snapshot_project
    ADD CONSTRAINT application_snapshot_project_application_id_fkey FOREIGN KEY (application_id) REFERENCES public.application_resume_snapshot(application_id) ON DELETE CASCADE;


--
-- Name: application_snapshot_skill application_snapshot_skill_application_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_snapshot_skill
    ADD CONSTRAINT application_snapshot_skill_application_id_fkey FOREIGN KEY (application_id) REFERENCES public.application_resume_snapshot(application_id) ON DELETE CASCADE;


--
-- Name: application_status_history application_status_application_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_status_history
    ADD CONSTRAINT application_status_application_fk FOREIGN KEY (application_id) REFERENCES public.application(application_id) ON DELETE CASCADE;


--
-- Name: application_status_history application_status_history_changed_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application_status_history
    ADD CONSTRAINT application_status_history_changed_by_fkey FOREIGN KEY (changed_by) REFERENCES public.app_user(user_id) ON DELETE SET NULL;


--
-- Name: application application_vacancy_version_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.application
    ADD CONSTRAINT application_vacancy_version_fk FOREIGN KEY (vacancy_id, vacancy_version) REFERENCES public.vacancy_history(vacancy_id, version) ON DELETE CASCADE;


--
-- Name: chat chat_application_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.chat
    ADD CONSTRAINT chat_application_fk FOREIGN KEY (application_id) REFERENCES public.application(application_id) ON DELETE CASCADE;


--
-- Name: employer_culture employer_culture_employer_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.employer_culture
    ADD CONSTRAINT employer_culture_employer_id_fkey FOREIGN KEY (employer_id) REFERENCES public.employer_profile(user_id) ON DELETE CASCADE;


--
-- Name: employer_profile employer_profile_user_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.employer_profile
    ADD CONSTRAINT employer_profile_user_fk FOREIGN KEY (user_id) REFERENCES public.app_user(user_id) ON DELETE CASCADE;


--
-- Name: employer_technology employer_technology_employer_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.employer_technology
    ADD CONSTRAINT employer_technology_employer_id_fkey FOREIGN KEY (employer_id) REFERENCES public.employer_profile(user_id) ON DELETE CASCADE;


--
-- Name: favorite_vacancy favorite_vacancy_user_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.favorite_vacancy
    ADD CONSTRAINT favorite_vacancy_user_fk FOREIGN KEY (user_id) REFERENCES public.app_user(user_id) ON DELETE CASCADE;


--
-- Name: favorite_vacancy favorite_vacancy_vacancy_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.favorite_vacancy
    ADD CONSTRAINT favorite_vacancy_vacancy_fk FOREIGN KEY (vacancy_id) REFERENCES public.vacancy(vacancy_id) ON DELETE CASCADE;


--
-- Name: message message_chat_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message
    ADD CONSTRAINT message_chat_fk FOREIGN KEY (chat_id) REFERENCES public.chat(chat_id) ON DELETE CASCADE;


--
-- Name: message message_sender_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message
    ADD CONSTRAINT message_sender_fk FOREIGN KEY (sender_id) REFERENCES public.app_user(user_id);


--
-- Name: notification notification_application_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification
    ADD CONSTRAINT notification_application_id_fkey FOREIGN KEY (application_id) REFERENCES public.application(application_id) ON DELETE SET NULL;


--
-- Name: notification notification_status_history_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification
    ADD CONSTRAINT notification_status_history_id_fkey FOREIGN KEY (status_history_id) REFERENCES public.application_status_history(status_history_id) ON DELETE SET NULL;


--
-- Name: notification notification_topic_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification
    ADD CONSTRAINT notification_topic_fk FOREIGN KEY (topic_id) REFERENCES public.notification_topic(topic_id);


--
-- Name: notification notification_user_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification
    ADD CONSTRAINT notification_user_fk FOREIGN KEY (user_id) REFERENCES public.app_user(user_id) ON DELETE CASCADE;


--
-- Name: notification notification_vacancy_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification
    ADD CONSTRAINT notification_vacancy_id_fkey FOREIGN KEY (vacancy_id) REFERENCES public.vacancy(vacancy_id) ON DELETE SET NULL;


--
-- Name: pdf_document pdf_document_resume_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pdf_document
    ADD CONSTRAINT pdf_document_resume_fk FOREIGN KEY (resume_id) REFERENCES public.resume(resume_id) ON DELETE CASCADE;


--
-- Name: resume_category resume_category_category_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_category
    ADD CONSTRAINT resume_category_category_fk FOREIGN KEY (category_id) REFERENCES public.category(category_id) ON DELETE CASCADE;


--
-- Name: resume_category resume_category_resume_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_category
    ADD CONSTRAINT resume_category_resume_fk FOREIGN KEY (resume_id) REFERENCES public.resume(resume_id) ON DELETE CASCADE;


--
-- Name: resume_education resume_education_resume_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_education
    ADD CONSTRAINT resume_education_resume_id_fkey FOREIGN KEY (resume_id) REFERENCES public.resume(resume_id) ON DELETE CASCADE;


--
-- Name: resume_experience resume_experience_resume_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_experience
    ADD CONSTRAINT resume_experience_resume_id_fkey FOREIGN KEY (resume_id) REFERENCES public.resume(resume_id) ON DELETE CASCADE;


--
-- Name: resume_legacy_content resume_legacy_content_resume_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_legacy_content
    ADD CONSTRAINT resume_legacy_content_resume_id_fkey FOREIGN KEY (resume_id) REFERENCES public.resume(resume_id) ON DELETE CASCADE;


--
-- Name: resume_project resume_project_resume_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_project
    ADD CONSTRAINT resume_project_resume_id_fkey FOREIGN KEY (resume_id) REFERENCES public.resume(resume_id) ON DELETE CASCADE;


--
-- Name: resume resume_seeker_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume
    ADD CONSTRAINT resume_seeker_fk FOREIGN KEY (seeker_id) REFERENCES public.seeker_profile(user_id) ON DELETE CASCADE;


--
-- Name: resume_skill resume_skill_resume_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resume_skill
    ADD CONSTRAINT resume_skill_resume_id_fkey FOREIGN KEY (resume_id) REFERENCES public.resume(resume_id) ON DELETE CASCADE;


--
-- Name: seeker_education seeker_education_seeker_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_education
    ADD CONSTRAINT seeker_education_seeker_id_fkey FOREIGN KEY (seeker_id) REFERENCES public.seeker_profile(user_id) ON DELETE CASCADE;


--
-- Name: seeker_experience seeker_experience_seeker_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_experience
    ADD CONSTRAINT seeker_experience_seeker_id_fkey FOREIGN KEY (seeker_id) REFERENCES public.seeker_profile(user_id) ON DELETE CASCADE;


--
-- Name: seeker_profile seeker_profile_user_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_profile
    ADD CONSTRAINT seeker_profile_user_fk FOREIGN KEY (user_id) REFERENCES public.app_user(user_id) ON DELETE CASCADE;


--
-- Name: seeker_project seeker_project_seeker_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_project
    ADD CONSTRAINT seeker_project_seeker_id_fkey FOREIGN KEY (seeker_id) REFERENCES public.seeker_profile(user_id) ON DELETE CASCADE;


--
-- Name: seeker_skill seeker_skill_seeker_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.seeker_skill
    ADD CONSTRAINT seeker_skill_seeker_id_fkey FOREIGN KEY (seeker_id) REFERENCES public.seeker_profile(user_id) ON DELETE CASCADE;


--
-- Name: vacancy_category vacancy_category_category_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy_category
    ADD CONSTRAINT vacancy_category_category_fk FOREIGN KEY (category_id) REFERENCES public.category(category_id) ON DELETE CASCADE;


--
-- Name: vacancy_category vacancy_category_vacancy_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy_category
    ADD CONSTRAINT vacancy_category_vacancy_fk FOREIGN KEY (vacancy_id) REFERENCES public.vacancy(vacancy_id) ON DELETE CASCADE;


--
-- Name: vacancy vacancy_employer_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy
    ADD CONSTRAINT vacancy_employer_fk FOREIGN KEY (employer_id) REFERENCES public.employer_profile(user_id) ON DELETE CASCADE;


--
-- Name: vacancy_history vacancy_history_vacancy_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy_history
    ADD CONSTRAINT vacancy_history_vacancy_fk FOREIGN KEY (vacancy_id) REFERENCES public.vacancy(vacancy_id) ON DELETE CASCADE;


--
-- Name: vacancy_note vacancy_note_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy_note
    ADD CONSTRAINT vacancy_note_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.app_user(user_id) ON DELETE CASCADE;


--
-- Name: vacancy_note vacancy_note_vacancy_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy_note
    ADD CONSTRAINT vacancy_note_vacancy_id_fkey FOREIGN KEY (vacancy_id) REFERENCES public.vacancy(vacancy_id) ON DELETE CASCADE;


--
-- Name: vacancy_version_skill vacancy_version_skill_history_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vacancy_version_skill
    ADD CONSTRAINT vacancy_version_skill_history_fk FOREIGN KEY (vacancy_id, version) REFERENCES public.vacancy_history(vacancy_id, version) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--

\unrestrict ib7AiWPoh11YEQeasammV4zSVTeU1wxaqhdxqDe9FC6djjSUdO2Tpc17Bu0zTyU

