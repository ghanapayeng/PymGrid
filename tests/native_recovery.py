"""Socket-free integration check. Real PostgreSQL functions and Go image code,
with pipes and local files in place of the network and object store."""
import hashlib
import json
import multiprocessing as mp
from pathlib import Path
import subprocess as sp
import tempfile
import time

from PIL import Image


def fixture(folder):
    for i in range(100):
        Image.new("RGB", (320, 240), (i, 90, 180)).save(folder / f"{i}.png")


def worker(pipe, root):
    while True:
        item = pipe.recv()
        if item is None:
            return
        name, target = item
        source = (root / name).read_bytes()
        raw = sp.check_output([root / "resize", "160", "120"], input=source)
        assert raw[:32] == hashlib.sha256(source).digest()
        pipe.send("ready")
        if pipe.recv() == "commit":
            (root / "outputs" / target).write_bytes(raw[32:])
            pipe.send("done")


def trial(root, sql):
    sql("""INSERT INTO workers(name,status,last_heartbeat_at,cpu_cores,memory_bytes)
        SELECT 'w'||i,'online',now(),1,536870912 FROM generate_series(1,3) i;
        WITH job AS (INSERT INTO jobs(target_width,target_height) VALUES (160,120) RETURNING id)
        INSERT INTO tasks(job_id,input_key) SELECT id,i||'.png' FROM job,generate_series(0,99) i;""")
    pipes = {}
    processes = {}
    for name in ("w1", "w2", "w3"):
        pipes[name], child = mp.Pipe()
        processes[name] = mp.Process(target=worker, args=(child, root), daemon=True)
        processes[name].start()
        child.close()
    done = 0
    start = time.monotonic()
    while done < 100:
        assert time.monotonic()-start < 90, "recovery timed out"
        alive = ",".join(f"'{name}'" for name in pipes)
        rows = sql(f"""UPDATE workers SET last_heartbeat_at=clock_timestamp() WHERE name IN ({alive});
            SELECT schedule_images();
            SELECT coalesce(json_agg(row_to_json(r)), '[]')::text AS payload FROM
            (SELECT w.name,a.worker_id,a.id,t.id AS task,t.input_key FROM workers w
            JOIN attempts a ON a.worker_id=w.id JOIN tasks t ON t.id=a.task_id
            WHERE a.status='running' AND w.name IN ({alive})) r;""")
        for row in rows:
            pipes[row["name"]].send((row["input_key"], row["task"]+".png"))
        completed = []
        for row in rows:
            name = row["name"]
            pipe = pipes[name]
            assert pipe.poll(10) and pipe.recv() == "ready"
            if name == "w2" and done >= 45:
                processes[name].kill()
                processes[name].join()
                pipes.pop(name).close()
                stopped = time.monotonic()-start
                interrupted = row["task"]
                continue
            pipe.send("commit")
            assert pipe.poll(10) and pipe.recv() == "done"
            completed.append(f"SELECT finish_attempt('{row['id']}','{row['worker_id']}','succeeded');")
            done += 1
        if completed:
            sql(" ".join(completed))
        else:
            time.sleep(.2)
    elapsed = time.monotonic()-start
    for pipe in pipes.values():
        pipe.send(None)
    for process in processes.values():
        process.join(5)
    history = sql("""SELECT json_agg(row_to_json(r))::text AS payload FROM
        (SELECT t.id,t.input_key,a.attempt_no,w.name,a.status,
        round(extract(epoch from a.finished_at-a.started_at),3) AS seconds
        FROM tasks t JOIN attempts a ON t.id=a.task_id JOIN workers w ON w.id=a.worker_id
        ORDER BY t.input_key,a.attempt_no) r;""")
    retry = [r for r in history if r["id"] == interrupted]
    assert [r["status"] for r in retry] == ["expired","succeeded"]
    assert retry[1]["name"] != "w2"
    assert len(history) == 101
    assert len(list((root/"outputs").glob("*.png"))) == 100
    winners = [r for r in history if r["status"]=="succeeded"]
    assert len({r["input_key"] for r in winners}) == 100
    for row in winners:
        with Image.open(root/"outputs"/(row["id"]+".png")) as img:
            assert img.size == (160,120)
            assert img.convert("RGB").getpixel((0,0)) == (int(Path(row["input_key"]).stem),90,180)
    print(json.dumps(dict(elapsed_s=round(elapsed,3),stop_s=round(stopped,3),
        verified=len(winners),retry=retry,counts={n:sum(r["name"]==n for r in winners) for n in processes})),flush=True)


def main():
    pg = Path(sp.check_output(["pg_config","--bindir"],text=True).strip())
    with tempfile.TemporaryDirectory() as d:
        root = Path(d)
        fixture(root)
        (root/"outputs").mkdir()
        sp.run(["go","build","-o",root/"resize","./cmd/resize"],check=True)
        sp.run([pg/"initdb","-D",root/"db","-A","trust"],stdout=sp.DEVNULL,check=True)
        with sp.Popen([pg/"postgres","--single","-j","-D",root/"db","postgres"],
                      stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.STDOUT,text=True) as db:
            def sql(query):
                db.stdin.write(query.replace("\n\n","\n")+"\n\nSELECT 1 AS barrier;\n\n")
                db.stdin.flush()
                result = None
                for line in db.stdout:
                    if "ERROR:" in line or "FATAL:" in line:
                        raise RuntimeError(line)
                    if 'payload = "' in line:
                        result=json.loads(line.split('payload = "',1)[1].rsplit('"\t',1)[0])
                    if 'barrier = "1"' in line:
                        return result
                raise RuntimeError("postgres stopped")
            for migration in sorted(Path("internal/database").glob("*.sql")):
                sql(migration.read_text())
            trial(root,sql)
            db.stdin.close()
            db.stdout.read()


if __name__ == "__main__":
    mp.set_start_method("spawn")
    main()
