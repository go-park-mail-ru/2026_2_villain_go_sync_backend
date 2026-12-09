\getenv vacancy_password VACANCY_DB_PASSWORD

BEGIN;

CREATE EXTENSION IF NOT EXISTS pg_stat_statements;

SELECT 'CREATE ROLE hirenoon_vacancy'
    WHERE NOT EXISTS (
    SELECT 1 FROM pg_roles
    WHERE rolname = 'hirenoon_vacancy'
)
    \gexec

ALTER ROLE hirenoon_vacancy
    LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE
    NOREPLICATION NOBYPASSRLS NOINHERIT
    PASSWORD :'vacancy_password';

GRANT CONNECT ON DATABASE :"DBNAME" TO hirenoon_vacancy;
GRANT USAGE ON SCHEMA public TO hirenoon_vacancy;

GRANT SELECT (user_id, role)
    ON app_user TO hirenoon_vacancy;

GRANT SELECT ON category TO hirenoon_vacancy;

GRANT SELECT, INSERT, UPDATE
    ON employer_profile TO hirenoon_vacancy;

GRANT SELECT, INSERT, DELETE
      ON employer_technology, employer_culture, vacancy_category
          TO hirenoon_vacancy;

GRANT SELECT, INSERT, UPDATE, DELETE
    ON vacancy TO hirenoon_vacancy;

GRANT SELECT, INSERT
      ON vacancy_history, vacancy_version_skill
          TO hirenoon_vacancy;

GRANT SELECT (application_id, vacancy_id)
    ON application TO hirenoon_vacancy;

GRANT SELECT (application_id, status, changed_at, status_history_id)
    ON application_status_history TO hirenoon_vacancy;

GRANT SELECT (application_id)
    ON application_resume_snapshot TO hirenoon_vacancy;

SELECT format('GRANT USAGE ON SEQUENCE %s TO hirenoon_vacancy', seq)
FROM (VALUES
          ('vacancy', 'vacancy_id'),
          ('vacancy_version_skill', 'skill_id'),
          ('employer_technology', 'technology_id'),
          ('employer_culture', 'culture_id')
     ) AS t(table_name, column_name)
         CROSS JOIN LATERAL
    pg_get_serial_sequence(
                           format('public.%I', table_name), column_name
        ) AS seq
WHERE seq IS NOT NULL
    \gexec

ALTER ROLE hirenoon_vacancy
    SET statement_timeout = '3s';

ALTER ROLE hirenoon_vacancy
    SET lock_timeout = '1s';

COMMIT;
