BEGIN;
SET LOCAL aflow.hierarchy='on';
INSERT INTO organizations(id,name,slug,created_at) VALUES(gen_random_uuid(),'Benchmark','bench',now()) RETURNING id AS org \gset
INSERT INTO users(id,username,email,display_name,password_hash,platform_role,status,created_at,updated_at)
 SELECT md5('user'||i)::uuid,'bench'||i,'bench'||i||'@example.test','Test','unused','member','active',now(),now() FROM generate_series(1,1000) i;
INSERT INTO memberships SELECT :'org',md5('user'||i)::uuid,'member',now() FROM generate_series(1,1000) i;
INSERT INTO access_groups(id,organization_id,name,slug) SELECT md5('g'||i)::uuid,:'org','Group','g'||i FROM generate_series(0,99) i;
INSERT INTO projects(id,organization_id,name,slug,created_at,group_id) SELECT md5('p'||i)::uuid,:'org','Project','p'||i,now(),md5('g'||(i%100))::uuid FROM generate_series(1,2000) i;
INSERT INTO access_bindings(id,organization_id,user_id,group_id,builtin)
 SELECT gen_random_uuid(),:'org',md5('user'||i)::uuid,md5('g'||((i+j)%100))::uuid,'write' FROM generate_series(1,1000) i CROSS JOIN generate_series(0,4) j;
ANALYZE access_groups;
ANALYZE projects;
ANALYZE access_bindings;
ANALYZE users;
\timing
SELECT count(*) FROM effective_project_memberships WHERE user_id=md5('user1')::uuid;
\watch i=0.1 c=5
ROLLBACK;
