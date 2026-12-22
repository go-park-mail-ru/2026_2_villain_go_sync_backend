\set ON_ERROR_STOP on
\getenv auth_password AUTH_DB_PASSWORD
\getenv vacancy_password VACANCY_DB_PASSWORD
\getenv seeker_password SEEKER_DB_PASSWORD
\getenv application_password APPLICATION_DB_PASSWORD
\getenv notification_password NOTIFICATION_DB_PASSWORD

BEGIN;

SET LOCAL search_path = public;

SELECT pg_advisory_xact_lock(hashtext('hirenoon:runtime-roles'));

CREATE EXTENSION IF NOT EXISTS pg_stat_statements WITH SCHEMA public;

REVOKE SELECT ON pg_stat_statements, pg_stat_statements_info FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_stat_statements(boolean), pg_stat_statements_info() FROM PUBLIC;

SELECT format('CREATE ROLE %I', name)
FROM (VALUES ('hirenoon_auth'), ('hirenoon_vacancy'), ('hirenoon_seeker'), ('hirenoon_application'), ('hirenoon_notification')) AS runtime(name)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = runtime.name)
\gexec

ALTER ROLE hirenoon_auth LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT PASSWORD :'auth_password';
ALTER ROLE hirenoon_vacancy LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT PASSWORD :'vacancy_password';
ALTER ROLE hirenoon_seeker LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT PASSWORD :'seeker_password';
ALTER ROLE hirenoon_application LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT PASSWORD :'application_password';
ALTER ROLE hirenoon_notification LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT PASSWORD :'notification_password';

SELECT DISTINCT format('REVOKE %I FROM %I CASCADE', parent.rolname, member.rolname)
FROM pg_auth_members AS membership
JOIN pg_roles AS parent ON parent.oid = membership.roleid
JOIN pg_roles AS member ON member.oid = membership.member
WHERE member.rolname IN ('hirenoon_auth', 'hirenoon_vacancy', 'hirenoon_seeker', 'hirenoon_application', 'hirenoon_notification')
\gexec

REVOKE ALL ON DATABASE :"DBNAME" FROM hirenoon_auth, hirenoon_vacancy, hirenoon_seeker, hirenoon_application, hirenoon_notification;
REVOKE ALL ON SCHEMA public FROM hirenoon_auth, hirenoon_vacancy, hirenoon_seeker, hirenoon_application, hirenoon_notification;
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM hirenoon_auth, hirenoon_vacancy, hirenoon_seeker, hirenoon_application, hirenoon_notification;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM hirenoon_auth, hirenoon_vacancy, hirenoon_seeker, hirenoon_application, hirenoon_notification;
REVOKE ALL ON ALL ROUTINES IN SCHEMA public FROM hirenoon_auth, hirenoon_vacancy, hirenoon_seeker, hirenoon_application, hirenoon_notification;

SELECT format('REVOKE ALL (%s) ON TABLE %I.%I FROM hirenoon_auth, hirenoon_vacancy, hirenoon_seeker, hirenoon_application, hirenoon_notification',
              string_agg(quote_ident(attname), ', ' ORDER BY attnum), nspname, relname)
FROM pg_attribute
JOIN pg_class ON pg_class.oid = attrelid
JOIN pg_namespace ON pg_namespace.oid = relnamespace
WHERE nspname = 'public'
  AND relkind IN ('r', 'p', 'v', 'm', 'f')
  AND attnum > 0 AND NOT attisdropped
GROUP BY nspname, relname
\gexec

GRANT CONNECT ON DATABASE :"DBNAME" TO hirenoon_auth, hirenoon_vacancy, hirenoon_seeker, hirenoon_application, hirenoon_notification;
GRANT USAGE ON SCHEMA public TO hirenoon_auth, hirenoon_vacancy, hirenoon_seeker, hirenoon_application, hirenoon_notification;

GRANT SELECT (user_id, email, password_hash, role, created_at),
      INSERT (email, password_hash, role) ON app_user TO hirenoon_auth;
GRANT SELECT (user_id) ON employer_profile TO hirenoon_auth;

GRANT SELECT (user_id, role) ON app_user TO hirenoon_vacancy, hirenoon_seeker, hirenoon_application;
GRANT SELECT (category_id, name) ON category TO hirenoon_vacancy;
GRANT SELECT (application_id, vacancy_id) ON application TO hirenoon_vacancy;
GRANT SELECT (application_id, status, changed_at, status_history_id)
    ON application_status_history TO hirenoon_vacancy;
GRANT SELECT (application_id) ON application_resume_snapshot TO hirenoon_vacancy;
GRANT SELECT, INSERT, UPDATE ON employer_profile TO hirenoon_vacancy;
GRANT SELECT, INSERT, DELETE ON employer_technology, employer_culture, vacancy_category TO hirenoon_vacancy;
GRANT SELECT, INSERT, UPDATE, DELETE ON vacancy TO hirenoon_vacancy;
GRANT SELECT, INSERT ON vacancy_history, vacancy_version_skill TO hirenoon_vacancy;

GRANT SELECT (user_id, vacancy_id, created_at), INSERT (user_id, vacancy_id), DELETE
    ON favorite_vacancy TO hirenoon_vacancy;
GRANT UPDATE (updated_at) ON favorite_vacancy TO hirenoon_vacancy;
GRANT SELECT (user_id, vacancy_id, body), INSERT (user_id, vacancy_id, body),
    UPDATE (body, updated_at), DELETE ON vacancy_note TO hirenoon_vacancy;

GRANT SELECT, INSERT, UPDATE ON seeker_profile TO hirenoon_seeker;
GRANT SELECT, INSERT, DELETE ON seeker_experience, seeker_education, seeker_skill, seeker_project,
    resume_experience, resume_education, resume_skill, resume_project TO hirenoon_seeker;
GRANT SELECT, INSERT, UPDATE, DELETE ON resume TO hirenoon_seeker;
GRANT INSERT, UPDATE, SELECT ON resume_legacy_content TO hirenoon_seeker;
GRANT SELECT (application_id, vacancy_id) ON application TO hirenoon_seeker;
GRANT SELECT (vacancy_id, employer_id) ON vacancy TO hirenoon_seeker;
GRANT SELECT (application_id, source_resume_id) ON application_resume_snapshot TO hirenoon_seeker;

GRANT SELECT (vacancy_id, employer_id) ON vacancy TO hirenoon_application;
GRANT SELECT (vacancy_id, version, title) ON vacancy_history TO hirenoon_application;
GRANT SELECT (user_id, company_name) ON employer_profile TO hirenoon_application;
GRANT SELECT (user_id, first_name, last_name, avatar_key) ON seeker_profile TO hirenoon_application;
GRANT SELECT (resume_id, seeker_id, deleted_at, title, description, target_position, city,
    employment_type, work_format, work_schedule, salary_from, portfolio_url, languages)
    ON resume TO hirenoon_application;
GRANT SELECT (resume_id, experience_text, education_text) ON resume_legacy_content TO hirenoon_application;
GRANT SELECT (resume_id, position, company_name, position_title, started_on, ended_on, is_current, achievements)
    ON resume_experience TO hirenoon_application;
GRANT SELECT (resume_id, position, record_type, institution, completion_year, specialization)
    ON resume_education TO hirenoon_application;
GRANT SELECT (resume_id, position, name) ON resume_skill TO hirenoon_application;
GRANT SELECT (resume_id, position, title, url, description) ON resume_project TO hirenoon_application;
GRANT SELECT ON resume_category TO hirenoon_application;
GRANT SELECT (category_id, name) ON category TO hirenoon_application;
GRANT UPDATE (updated_at) ON vacancy, resume TO hirenoon_application;
GRANT SELECT, INSERT (vacancy_id, vacancy_version, seeker_id, cover_letter), UPDATE (updated_at)
    ON application TO hirenoon_application;
GRANT SELECT ON notification_topic TO hirenoon_notification;
GRANT SELECT, INSERT (user_id, topic_id, rendered_text, event_id, application_id, vacancy_id, created_at),
    UPDATE (is_read, read_at, dismissed_at, updated_at) ON notification TO hirenoon_notification;
GRANT SELECT, DELETE ON application_event_outbox TO hirenoon_application;
GRANT UPDATE (seen_at) ON application_status_history TO hirenoon_application;
GRANT SELECT, INSERT (application_id, status, reason_code, comment, changed_by, changed_at)
    ON application_status_history TO hirenoon_application;
GRANT SELECT (application_id, source_resume_id, title, description, legacy_experience_text, legacy_education_text,
        target_position, city, employment_type, work_format, work_schedule, salary_from, portfolio_url, languages,
        captured_at, is_sealed),
    INSERT (application_id, source_resume_id, title, description, legacy_experience_text, legacy_education_text,
        target_position, city, employment_type, work_format, work_schedule, salary_from, portfolio_url, languages),
    UPDATE (is_sealed) ON application_resume_snapshot TO hirenoon_application;
GRANT SELECT, INSERT ON application_snapshot_experience, application_snapshot_education,
    application_snapshot_skill, application_snapshot_project TO hirenoon_application;
GRANT INSERT ON application_snapshot_category TO hirenoon_application;

SELECT format('ALTER ROLE %I SET statement_timeout = %L; ALTER ROLE %I SET lock_timeout = %L',
              name, '3s', name, '1s')
FROM (VALUES ('hirenoon_auth'), ('hirenoon_vacancy'), ('hirenoon_seeker'), ('hirenoon_application'), ('hirenoon_notification')) AS runtime(name)
\gexec

REVOKE EXECUTE ON FUNCTION create_application(bigint, integer, bigint, bigint, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION create_application(bigint, integer, bigint, bigint, text) TO hirenoon_application;

COMMIT;
