VACUUM (ANALYZE) application;

SELECT user_id AS employer_id
FROM app_user
WHERE email = 'perf.employer@example.org'
\gset

PREPARE perf_count_index (bigint) AS
SELECT COALESCE(SUM((
    SELECT COUNT(*)
    FROM application a
    WHERE a.vacancy_id = v.vacancy_id
)), 0)::bigint
FROM vacancy v
WHERE v.employer_id = $1;

EXPLAIN (ANALYZE, BUFFERS)
EXECUTE perf_count_index(:employer_id);

DEALLOCATE perf_count_index;

