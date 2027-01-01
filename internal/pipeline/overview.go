package pipeline

// Keep the worker and job views on the same database snapshot.
const overviewSQL = `SELECT json_build_object(
 'workers', coalesce((SELECT json_agg(wr ORDER BY wr.name) FROM (
 SELECT w.name,w.status,w.cpu_cores AS cores,w.memory_bytes/1048576 AS mib,
 floor(extract(epoch from now()-w.last_heartbeat_at)) AS age,a.task_id AS task,a.attempt_no AS attempt
 FROM workers w LEFT JOIN attempts a ON a.worker_id=w.id AND a.status='running') wr),'[]'),
 'jobs',coalesce((SELECT json_agg(jr ORDER BY jr.created_at DESC) FROM (
 SELECT j.id,j.created_at,j.status,j.target_width AS width,j.target_height AS height,
 count(*) AS total,count(*) FILTER(WHERE t.status='succeeded') AS done,
 count(*) FILTER(WHERE t.status='failed') AS failed,
 count(*) FILTER(WHERE t.status='queued') AS queued,
 floor(extract(epoch from coalesce(j.finished_at,now())-j.created_at)) AS elapsed,
 (SELECT count(*) FROM attempts a JOIN tasks b ON a.task_id=b.id WHERE b.job_id=j.id AND a.attempt_no>1) AS retries
 FROM jobs j JOIN tasks t ON j.id=t.job_id GROUP BY j.id ORDER BY j.created_at DESC LIMIT 20) jr),'[]'))`
