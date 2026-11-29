\getenv auth_password AUTH_DB_PASSWORD
\getenv vacancy_password VACANCY_DB_PASSWORD
\getenv seeker_password SEEKER_DB_PASSWORD
\getenv application_password APPLICATION_DB_PASSWORD

BEGIN;

SELECT pg_advisory_xact_lock(hashtext('hirenoon:runtime-roles'));

SELECT format('CREATE ROLE %I', name)
FROM (VALUES ('hirenoon_auth'), ('hirenoon_vacancy'), ('hirenoon_seeker'), ('hirenoon_application')) AS runtime(name)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = runtime.name)
\gexec

ALTER ROLE hirenoon_auth LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT PASSWORD :'auth_password';
ALTER ROLE hirenoon_vacancy LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT PASSWORD :'vacancy_password';
ALTER ROLE hirenoon_seeker LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT PASSWORD :'seeker_password';
ALTER ROLE hirenoon_application LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT PASSWORD :'application_password';

GRANT CONNECT ON DATABASE :"DBNAME" TO hirenoon_auth, hirenoon_vacancy, hirenoon_seeker, hirenoon_application;
GRANT USAGE ON SCHEMA public TO hirenoon_auth, hirenoon_vacancy, hirenoon_seeker, hirenoon_application;

GRANT SELECT, INSERT ON app_user TO hirenoon_auth;

GRANT SELECT (user_id, role) ON app_user TO hirenoon_vacancy, hirenoon_seeker, hirenoon_application;
GRANT SELECT ON category, application, application_resume_snapshot TO hirenoon_vacancy;
GRANT SELECT, INSERT, UPDATE ON employer_profile TO hirenoon_vacancy;
GRANT SELECT, INSERT, DELETE ON employer_technology, employer_culture, vacancy_category TO hirenoon_vacancy;
GRANT SELECT, INSERT, UPDATE, DELETE ON vacancy TO hirenoon_vacancy;
GRANT SELECT, INSERT ON vacancy_history, vacancy_version_skill TO hirenoon_vacancy;

GRANT SELECT, INSERT, UPDATE ON seeker_profile TO hirenoon_seeker;
GRANT SELECT, INSERT, DELETE ON seeker_experience, seeker_education, seeker_skill, seeker_project,
    resume_experience, resume_education, resume_skill, resume_project TO hirenoon_seeker;
GRANT SELECT, INSERT, UPDATE, DELETE ON resume TO hirenoon_seeker;
GRANT INSERT, UPDATE, SELECT ON resume_legacy_content TO hirenoon_seeker;
GRANT SELECT ON application, vacancy, application_resume_snapshot TO hirenoon_seeker;

GRANT SELECT ON vacancy, vacancy_history, employer_profile, seeker_profile, resume,
    resume_legacy_content, resume_experience, resume_education, resume_skill, resume_project,
    resume_category, category TO hirenoon_application;
GRANT UPDATE (updated_at) ON vacancy, resume TO hirenoon_application;
GRANT SELECT, INSERT ON application, application_status_history, application_resume_snapshot TO hirenoon_application;
GRANT UPDATE (updated_at) ON application TO hirenoon_application;
GRANT UPDATE (is_sealed) ON application_resume_snapshot TO hirenoon_application;
GRANT INSERT ON application_snapshot_experience, application_snapshot_education, application_snapshot_skill,
    application_snapshot_project, application_snapshot_category TO hirenoon_application;

SELECT format('GRANT USAGE ON SEQUENCE %s TO %I', seq, role_name)
FROM (VALUES
    ('hirenoon_auth', 'app_user', 'user_id'),
    ('hirenoon_vacancy', 'vacancy', 'vacancy_id'),
    ('hirenoon_vacancy', 'vacancy_version_skill', 'skill_id'),
    ('hirenoon_vacancy', 'employer_technology', 'technology_id'),
    ('hirenoon_vacancy', 'employer_culture', 'culture_id'),
    ('hirenoon_seeker', 'resume', 'resume_id'),
    ('hirenoon_seeker', 'resume_experience', 'experience_id'),
    ('hirenoon_seeker', 'resume_education', 'education_id'),
    ('hirenoon_seeker', 'resume_skill', 'skill_id'),
    ('hirenoon_seeker', 'resume_project', 'project_id'),
    ('hirenoon_seeker', 'seeker_experience', 'experience_id'),
    ('hirenoon_seeker', 'seeker_education', 'education_id'),
    ('hirenoon_seeker', 'seeker_skill', 'skill_id'),
    ('hirenoon_seeker', 'seeker_project', 'project_id'),
    ('hirenoon_application', 'application', 'application_id'),
    ('hirenoon_application', 'application_status_history', 'status_history_id')
) AS runtime(role_name, table_name, column_name)
CROSS JOIN LATERAL pg_get_serial_sequence(format('public.%I', table_name), column_name) AS seq
WHERE seq IS NOT NULL
\gexec

GRANT EXECUTE ON FUNCTION create_application(bigint, integer, bigint, bigint, text) TO hirenoon_application;

COMMIT;
