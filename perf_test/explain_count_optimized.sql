SELECT user_id AS employer_id
FROM app_user
WHERE email = 'perf.employer@example.org'
    \gset

PREPARE perf_count_fast (
    bigint, text, bigint, timestamptz, timestamptz
) AS
SELECT COUNT(*)
FROM application a
         JOIN vacancy v ON v.vacancy_id = a.vacancy_id
WHERE v.employer_id = $1
  AND $2::text = ''
AND ($3::bigint IS NULL OR a.vacancy_id = $3)
AND ($4::timestamptz IS NULL OR a.created_at >= $4)
AND ($5::timestamptz IS NULL OR a.created_at < $5);

SET plan_cache_mode = force_custom_plan;

EXPLAIN (ANALYZE, BUFFERS)
EXECUTE perf_count_fast(:employer_id, '', NULL, NULL, NULL);

SET plan_cache_mode = force_generic_plan;

EXPLAIN (ANALYZE, BUFFERS)
EXECUTE perf_count_fast(:employer_id, '', NULL, NULL, NULL);

DEALLOCATE perf_count_fast;
           