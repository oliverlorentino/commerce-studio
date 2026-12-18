CREATE TABLE IF NOT EXISTS projects (
 id text PRIMARY KEY, revision bigint NOT NULL, updated bigint NOT NULL,
 body bytea NOT NULL, summary bytea NOT NULL, ordinal bigserial UNIQUE
);
CREATE INDEX IF NOT EXISTS recent ON projects(updated DESC,ordinal DESC);
CREATE TABLE IF NOT EXISTS assets (
 id text PRIMARY KEY, project text REFERENCES projects(id), mime text NOT NULL, body bytea NOT NULL
);
CREATE TABLE IF NOT EXISTS tasks (
 seq bigserial PRIMARY KEY, id text UNIQUE NOT NULL, project text NOT NULL REFERENCES projects(id),
 revision bigint NOT NULL, mode text NOT NULL, stage text NOT NULL, question text NOT NULL,
 created bigint NOT NULL, updated bigint NOT NULL, state text NOT NULL, detail text NOT NULL,
 result bytea NOT NULL, provider text NOT NULL, search_limit integer NOT NULL DEFAULT 0,
 durable boolean NOT NULL DEFAULT false, paused boolean NOT NULL DEFAULT false,
 control_version bigint NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS active_task ON tasks(project) WHERE state='running';
CREATE INDEX IF NOT EXISTS project_history ON tasks(project,seq DESC);
CREATE TABLE IF NOT EXISTS run_inputs (
 task text PRIMARY KEY REFERENCES tasks(id), snapshot bytea NOT NULL
);
CREATE TABLE IF NOT EXISTS outbox (
 id bigserial PRIMARY KEY, task text NOT NULL REFERENCES tasks(id), kind text NOT NULL,
 due_at timestamptz DEFAULT now() NOT NULL, attempts integer DEFAULT 0 NOT NULL,
 delivered_at timestamptz, UNIQUE(task, kind)
);
CREATE INDEX IF NOT EXISTS due_outbox ON outbox(due_at) WHERE delivered_at IS NULL;
CREATE TABLE IF NOT EXISTS operations (
 task text NOT NULL REFERENCES tasks(id), position integer NOT NULL, kind text NOT NULL,
 fingerprint bytea NOT NULL, state text NOT NULL, response bytea, created_at timestamptz DEFAULT now(),
 PRIMARY KEY(task,position)
);
CREATE TABLE IF NOT EXISTS run_events (
 seq bigserial PRIMARY KEY, task text NOT NULL REFERENCES tasks(id),
 state text NOT NULL, detail text NOT NULL, paused boolean NOT NULL,
 control_version bigint NOT NULL, created_at timestamptz DEFAULT now()
);
CREATE INDEX IF NOT EXISTS run_feed ON run_events(task,seq);
CREATE OR REPLACE FUNCTION record_task_event() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.durable THEN
 INSERT INTO run_events(task,state,detail,paused,control_version)
 VALUES(NEW.id,NEW.state,NEW.detail,NEW.paused,NEW.control_version);
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER task_event AFTER INSERT OR UPDATE ON tasks FOR EACH ROW EXECUTE FUNCTION record_task_event();
