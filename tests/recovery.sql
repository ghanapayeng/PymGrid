-- Run only on a disposable database. No fixture changes are committed.
BEGIN;
TRUNCATE workers,jobs,tasks,attempts;
DO $test$
DECLARE first_id uuid; second_id uuid; old_id uuid; new_id uuid; jid uuid; tid uuid;
BEGIN
 INSERT INTO workers(name,status,last_heartbeat_at,cpu_cores,memory_bytes)
 VALUES ('small','online',clock_timestamp(),4,1024);
 INSERT INTO workers(name,status,last_heartbeat_at,cpu_cores,memory_bytes)
 VALUES ('one','online',clock_timestamp(),2,536870912) RETURNING id INTO first_id;
 INSERT INTO workers(name,status,last_heartbeat_at,cpu_cores,memory_bytes)
 VALUES ('two','online',clock_timestamp(),1,536870912) RETURNING id INTO second_id;
 INSERT INTO jobs(target_width,target_height) VALUES(80,60) RETURNING id INTO jid;
 INSERT INTO tasks(job_id,input_key) VALUES(jid,'batch-1/x.jpg') RETURNING id INTO tid;
 PERFORM schedule_images();
 PERFORM schedule_images();
 SELECT id INTO STRICT old_id FROM attempts WHERE worker_id=first_id;
 UPDATE workers SET last_heartbeat_at=now()-interval '1 minute' WHERE id=first_id;
 PERFORM schedule_images();
 SELECT id INTO STRICT new_id FROM attempts WHERE worker_id=second_id AND attempt_no=2 AND status='running';
 IF finish_attempt(old_id,first_id,'succeeded') OR finish_attempt(new_id,first_id,'succeeded') THEN RAISE EXCEPTION 'stale or wrong worker accepted'; END IF;
 IF NOT finish_attempt(new_id,second_id,'succeeded') THEN RAISE EXCEPTION 'winner rejected'; END IF;
 IF finish_attempt(new_id,second_id,'succeeded') OR finish_attempt(old_id,first_id,'failed') THEN RAISE EXCEPTION 'duplicate accepted'; END IF;
 IF (SELECT count(*) FROM tasks WHERE output_key=jid::text||'/'||tid::text||'.png')<>1 OR
 (SELECT status FROM jobs WHERE id=jid)<>'succeeded' THEN RAISE EXCEPTION 'missing result'; END IF;
 INSERT INTO jobs(target_width,target_height) VALUES(80,60) RETURNING id INTO jid;
 INSERT INTO tasks(job_id,input_key) VALUES(jid,'batch-2/x.jpg') RETURNING id INTO tid;
 FOR i IN 1..3 LOOP
 PERFORM schedule_images();
 SELECT id INTO STRICT new_id FROM attempts WHERE task_id=tid AND status='running' AND attempt_no=i;
 PERFORM finish_attempt(new_id,second_id,'failed');
 END LOOP;
 PERFORM schedule_images();
 IF (SELECT status FROM jobs WHERE id=jid)<>'failed' OR EXISTS(SELECT FROM tasks WHERE job_id=jid AND output_key IS NOT NULL)
 THEN RAISE EXCEPTION 'retry budget or phantom output'; END IF;
 RAISE NOTICE 'Recovery assertions passed';
END $test$;
ROLLBACK;
