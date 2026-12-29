-- Run against an isolated test database. All sample rows are rolled back.
BEGIN;
DO $test$
DECLARE
    w uuid;
    j uuid;
    t uuid;
BEGIN
    INSERT INTO workers(name) VALUES ('test-' || gen_random_uuid()) RETURNING id INTO w;
    INSERT INTO jobs(target_width,target_height) VALUES (320,240) RETURNING id INTO j;
    INSERT INTO tasks(job_id,input_key) VALUES (j,'input.png') RETURNING id INTO t;
    BEGIN
        INSERT INTO tasks(job_id,input_key) VALUES (j,'input.png');
        RAISE EXCEPTION 'duplicate input accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO attempts(task_id,worker_id,attempt_no) VALUES (t,gen_random_uuid(),1);
        RAISE EXCEPTION 'unknown worker accepted';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
    INSERT INTO attempts(task_id,worker_id,attempt_no) VALUES (t,w,1);
    BEGIN
        INSERT INTO attempts(task_id,worker_id,attempt_no) VALUES (t,w,2);
        RAISE EXCEPTION 'concurrent assignment accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    UPDATE attempts SET status='expired', finished_at=now() WHERE task_id=t;
    INSERT INTO attempts(task_id,worker_id,attempt_no) VALUES (t,w,2);
    UPDATE attempts SET status='succeeded', finished_at=now() WHERE task_id=t AND attempt_no=2;
    BEGIN
        UPDATE tasks SET status='succeeded' WHERE id=t;
        RAISE EXCEPTION 'missing output accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    UPDATE tasks SET status='succeeded', output_key='output.png' WHERE id=t;
    IF (SELECT count(*) FROM attempts WHERE task_id=t) <> 2 THEN
        RAISE EXCEPTION 'retry history lost';
    END IF;
    DELETE FROM jobs WHERE id=j;
    IF EXISTS (SELECT FROM tasks WHERE id=t) OR EXISTS (SELECT FROM attempts WHERE task_id=t) THEN
        RAISE EXCEPTION 'cascade failed';
    END IF;
END;
$test$;
ROLLBACK;
