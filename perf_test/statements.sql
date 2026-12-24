SELECT
    calls,
    round(total_exec_time::numeric, 2) AS total_ms,
    round(mean_exec_time::numeric, 2) AS avg_ms,
    shared_blks_hit,
    shared_blks_read,
    left(regexp_replace(query, '[[:space:]]+', ' ', 'g'), 180) AS query
FROM pg_stat_statements
WHERE dbid = (
    SELECT oid FROM pg_database
    WHERE datname = current_database()
)
ORDER BY total_exec_time DESC
LIMIT 10;
