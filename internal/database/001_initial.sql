BEGIN;
SET LOCAL search_path = pg_catalog, public;
SET LOCAL lock_timeout = '5s';
SELECT pg_advisory_xact_lock(72541001);
CREATE TABLE IF NOT EXISTS public.pymgrid_migrations (
    version integer PRIMARY KEY,
    applied_at timestamptz NOT NULL DEFAULT now()
);

DO $migration$
BEGIN
    IF EXISTS (SELECT FROM public.pymgrid_migrations WHERE version = 1) THEN
        RETURN;
    END IF;

    CREATE TABLE public.workers (
        id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
        name text NOT NULL UNIQUE CHECK (btrim(name) <> ''),
        status text NOT NULL DEFAULT 'offline' CHECK (status IN ('online','offline','draining')),
        cpu_cores integer CHECK (cpu_cores > 0),
        memory_bytes bigint CHECK (memory_bytes > 0),
        last_heartbeat_at timestamptz,
        created_at timestamptz NOT NULL DEFAULT now()
    );
    CREATE INDEX workers_heartbeat ON public.workers(status, last_heartbeat_at);

    CREATE TABLE public.jobs (
        id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
        target_width integer NOT NULL CHECK (target_width > 0),
        target_height integer NOT NULL CHECK (target_height > 0),
        status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','succeeded','failed','cancelled')),
        created_at timestamptz NOT NULL DEFAULT now(),
        started_at timestamptz,
        finished_at timestamptz,
        CHECK (finished_at >= started_at)
    );

    CREATE TABLE public.tasks (
        id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
        job_id uuid NOT NULL REFERENCES public.jobs(id) ON DELETE CASCADE,
        input_key text NOT NULL CHECK (btrim(input_key) <> ''),
        output_key text CHECK (btrim(output_key) <> ''),
        status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','succeeded','failed','cancelled')),
        created_at timestamptz NOT NULL DEFAULT now(),
        UNIQUE (job_id, input_key),
        UNIQUE (job_id, output_key),
        CHECK (status <> 'succeeded' OR output_key IS NOT NULL)
    );
    CREATE INDEX tasks_queue ON public.tasks(status, created_at);

    CREATE TABLE public.attempts (
        id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
        task_id uuid NOT NULL REFERENCES public.tasks(id) ON DELETE CASCADE,
        worker_id uuid NOT NULL REFERENCES public.workers(id),
        attempt_no integer NOT NULL CHECK (attempt_no > 0),
        status text NOT NULL DEFAULT 'running' CHECK (status IN ('running','succeeded','failed','expired','cancelled')),
        started_at timestamptz NOT NULL DEFAULT now(),
        finished_at timestamptz,
        error_message text,
        CHECK (finished_at >= started_at),
        CHECK ((status = 'running') = (finished_at IS NULL)),
        UNIQUE (task_id, attempt_no)
    );
    CREATE INDEX attempts_worker ON public.attempts(worker_id, status);
    CREATE UNIQUE INDEX attempts_active_or_done ON public.attempts(task_id)
        WHERE status IN ('running','succeeded');

    INSERT INTO public.pymgrid_migrations(version) VALUES (1);
END;
$migration$;
COMMIT;
