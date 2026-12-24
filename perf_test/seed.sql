\set ON_ERROR_STOP on

BEGIN;

-- Защита от случайного повторного запуска.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM app_user
        WHERE email = 'perf.employer@example.org'
          AND role = 'employer'
    ) THEN
        RAISE EXCEPTION 'Register perf employer first';
END IF;

    IF EXISTS (
        SELECT 1 FROM app_user
        WHERE email LIKE 'perf.seeker.%@example.org'
    ) OR EXISTS (
        SELECT 1 FROM vacancy v
        JOIN app_user u ON u.user_id = v.employer_id
        WHERE u.email = 'perf.employer@example.org'
    ) THEN
        RAISE EXCEPTION 'Performance test data already exists';
END IF;
END $$;

-- Профиль работодателя.
INSERT INTO employer_profile (user_id, company_name)
SELECT user_id, 'Тестовая компания'
FROM app_user
WHERE email = 'perf.employer@example.org'
    ON CONFLICT (user_id) DO UPDATE
                                 SET company_name = EXCLUDED.company_name;

-- 1000 тестовых соискателей.
INSERT INTO app_user (email, password_hash, role)
SELECT
    format('perf.seeker.%s@example.org', n),
    u.password_hash,
    'seeker'
FROM generate_series(1, 1000) AS n
         CROSS JOIN app_user u
WHERE u.email = 'perf.employer@example.org';

-- Профили соискателей.
INSERT INTO seeker_profile (
    user_id, first_name, last_name, city
)
SELECT
    user_id,
    (ARRAY['Иван', 'Анна', 'Мария', 'Алексей'])[1 + (user_id % 4)::int],
    (ARRAY['Иванов', 'Петров', 'Смирнов', 'Соколов'])[1 + (user_id % 4)::int],
    'Москва'
FROM app_user
WHERE email LIKE 'perf.seeker.%@example.org';

-- 100 вакансий.
INSERT INTO vacancy (employer_id, apply_until)
SELECT u.user_id, CURRENT_DATE + 365
FROM app_user u
         CROSS JOIN generate_series(1, 100)
WHERE u.email = 'perf.employer@example.org';

-- Первые версии вакансий.
INSERT INTO vacancy_history (
    vacancy_id, version, title, description,
    responsibilities, requirements,
    salary_from, salary_to, employment_type,
    experience_level, work_format, work_schedule, city
)
SELECT
    v.vacancy_id, 1, 'Go-разработчик',
    'Разработка серверных приложений',
    'Разработка и поддержка микросервисов',
    'Знание Go и PostgreSQL',
    100000, 150000, 'full',
    '1_3', 'remote', '5_2', 'Москва'
FROM vacancy v
         JOIN app_user u ON u.user_id = v.employer_id
WHERE u.email = 'perf.employer@example.org';

-- По одному резюме на соискателя.
INSERT INTO resume (
    seeker_id, title, target_position,
    description, city, salary_from,
    employment_type, work_format, work_schedule
)
SELECT
    user_id, 'Резюме Go-разработчика',
    'Backend-разработчик',
    'Опыт разработки серверных приложений',
    'Москва', 120000, 'full', 'remote', '5_2'
FROM app_user
WHERE email LIKE 'perf.seeker.%@example.org';

-- Навыки для каждого резюме.
INSERT INTO resume_skill (resume_id, name, position)
SELECT r.resume_id, s.name, s.position
FROM resume r
         JOIN app_user u ON u.user_id = r.seeker_id
         CROSS JOIN (VALUES
                         ('Go', 1),
                         ('PostgreSQL', 2),
                         ('Docker', 3),
                         ('Git', 4),
                         ('gRPC', 5)
) AS s(name, position)
WHERE u.email LIKE 'perf.seeker.%@example.org';

-- Опыт работы для каждого резюме.
INSERT INTO resume_experience (
    resume_id, company_name, position_title,
    started_on, ended_on, achievements, position
)
SELECT
    r.resume_id, 'Тестовая IT-компания', 'Разработчик',
    DATE '2022-01-01', DATE '2024-01-01',
    'Разработка REST API и работа с PostgreSQL', 1
FROM resume r
         JOIN app_user u ON u.user_id = r.seeker_id
WHERE u.email LIKE 'perf.seeker.%@example.org';

COMMIT;
