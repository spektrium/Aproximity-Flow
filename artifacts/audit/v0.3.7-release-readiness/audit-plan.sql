-- PostgreSQL 18, schema 33. No changes to the application table.
BEGIN;
CREATE TEMP TABLE probe (LIKE public.audit_events INCLUDING INDEXES);
INSERT INTO probe
SELECT gen_random_uuid(),NULL,'engine.run.create','target','success','test',
       now() - (i/10) * interval '1 second', md5((i%100)::text)::uuid, NULL
FROM generate_series(1,100000) AS i;
ANALYZE probe;
EXPLAIN (ANALYZE,BUFFERS)
SELECT * FROM probe WHERE project_id=md5('5')::uuid
ORDER BY created_at DESC,id DESC LIMIT 51;
EXPLAIN (ANALYZE,BUFFERS)
SELECT * FROM probe ORDER BY created_at DESC,id DESC LIMIT 1001;
ROLLBACK;
