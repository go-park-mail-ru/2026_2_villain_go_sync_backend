SELECT user_id AS employer_id
FROM app_user
WHERE email = 'perf.employer@example.org'
    \gset

PREPARE perf_count (
    bigint, text, bigint, timestamptz, timestamptz
) AS
SELECT COUNT(*)
FROM application AS a
         JOIN application_resume_snapshot AS snapshot
              ON snapshot.application_id = a.application_id
         JOIN seeker_profile AS sp
              ON a.seeker_id = sp.user_id
         JOIN vacancy_history AS vh
              ON vh.vacancy_id = a.vacancy_id
                  AND vh.version = a.vacancy_version
         JOIN vacancy AS v
              ON v.vacancy_id = a.vacancy_id
WHERE v.employer_id = $1
  AND ($2::text = '' OR (
       strpos(lower(COALESCE(sp.first_name, '')), lower($2)) > 0
    OR strpos(lower(COALESCE(sp.last_name, '')), lower($2)) > 0
    OR strpos(lower(concat_ws(' ', sp.first_name, sp.last_name)), lower($2)) > 0
    OR strpos(lower(vh.title), lower($2)) > 0
    OR strpos(lower(snapshot.title), lower($2)) > 0
    OR strpos(lower(COALESCE(snapshot.target_position, '')), lower($2)) > 0
))
  AND ($3::bigint IS NULL OR a.vacancy_id = $3)
  AND ($4::timestamptz IS NULL OR a.created_at >= $4)
  AND ($5::timestamptz IS NULL OR a.created_at < $5);

SET plan_cache_mode = force_custom_plan;

EXPLAIN (ANALYZE, BUFFERS)
EXECUTE perf_count(:employer_id, '', NULL, NULL, NULL);

SET plan_cache_mode = force_generic_plan;

EXPLAIN (ANALYZE, BUFFERS)
EXECUTE perf_count(:employer_id, '', NULL, NULL, NULL);

DEALLOCATE perf_count;
           