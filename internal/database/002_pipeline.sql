BEGIN;
SELECT pg_advisory_xact_lock(72541001);
CREATE UNIQUE INDEX IF NOT EXISTS one_active_worker ON public.attempts(worker_id) WHERE status='running';

-- Serialize state transitions, including the final job aggregate.
CREATE OR REPLACE FUNCTION public.finish_attempt(aid uuid, wid uuid, outcome text)
RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE a public.attempts; jid uuid; state text;
BEGIN
 PERFORM pg_advisory_xact_lock(72541002);
 SELECT * INTO a FROM public.attempts WHERE id=aid AND worker_id=wid AND status='running' FOR UPDATE;
 IF NOT FOUND OR outcome NOT IN ('expired','failed','succeeded') THEN RETURN false; END IF;
 IF outcome='succeeded' AND (a.started_at <= clock_timestamp()-interval '2 minutes' OR NOT EXISTS
 (SELECT FROM public.workers WHERE id=wid AND status='online' AND last_heartbeat_at>clock_timestamp()-interval '15 seconds')) THEN RETURN false; END IF;
 UPDATE public.attempts SET status=outcome,finished_at=clock_timestamp(),
 error_message=CASE WHEN outcome!='succeeded' THEN outcome END WHERE id=aid;
 state:=CASE WHEN outcome='succeeded' THEN 'succeeded' WHEN a.attempt_no>=3 THEN 'failed' ELSE 'queued' END;
 UPDATE public.tasks SET status=state,
 output_key=CASE WHEN state='succeeded' THEN job_id::text||'/'||id::text||'.png' END
 WHERE id=a.task_id RETURNING job_id INTO jid;
 IF NOT EXISTS (SELECT FROM public.tasks WHERE job_id=jid AND status IN ('queued','running')) THEN
 UPDATE public.jobs SET status=CASE WHEN EXISTS (SELECT FROM public.tasks WHERE job_id=jid AND status='failed')
 THEN 'failed' ELSE 'succeeded' END,finished_at=clock_timestamp() WHERE id=jid;
 END IF;
 RETURN true;
END $$;

CREATE OR REPLACE FUNCTION public.schedule_images() RETURNS void LANGUAGE plpgsql AS $$
DECLARE rec record; task public.tasks;
BEGIN
 PERFORM pg_advisory_xact_lock(72541002);
 FOR rec IN SELECT a.id,a.worker_id FROM public.attempts a JOIN public.workers w ON w.id=a.worker_id
 WHERE a.status='running' AND (w.status!='online' OR w.last_heartbeat_at IS NULL OR
 w.last_heartbeat_at<=clock_timestamp()-interval '15 seconds' OR a.started_at<=clock_timestamp()-interval '2 minutes')
 LOOP PERFORM public.finish_attempt(rec.id,rec.worker_id,'expired'); END LOOP;

 FOR rec IN SELECT w.id FROM public.workers w WHERE w.status='online' AND
 w.last_heartbeat_at>clock_timestamp()-interval '15 seconds' AND w.cpu_cores>=1 AND w.memory_bytes>=536870912
 AND NOT EXISTS(SELECT FROM public.attempts WHERE worker_id=w.id AND status='running')
 ORDER BY w.cpu_cores DESC,w.memory_bytes DESC,w.name
 LOOP
 SELECT t.* INTO task FROM public.tasks t JOIN public.jobs j ON j.id=t.job_id
 WHERE t.status='queued' AND j.status IN ('queued','running')
 ORDER BY t.created_at,t.id LIMIT 1 FOR UPDATE OF t;
 EXIT WHEN NOT FOUND;
 INSERT INTO public.attempts(task_id,worker_id,attempt_no)
 SELECT task.id,rec.id,count(*)+1 FROM public.attempts WHERE task_id=task.id;
 UPDATE public.tasks SET status='running' WHERE id=task.id;
 UPDATE public.jobs SET status='running',started_at=coalesce(started_at,clock_timestamp()) WHERE id=task.job_id;
 END LOOP;
END $$;
INSERT INTO public.pymgrid_migrations(version) VALUES(2) ON CONFLICT DO NOTHING;
COMMIT;
