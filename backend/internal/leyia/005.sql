CREATE TABLE leyia.smart_keys (
  key_id bigint PRIMARY KEY,
  user_id bigint NOT NULL,
  enabled boolean NOT NULL,
  revision bigint NOT NULL CHECK (revision>0),
  policy jsonb NOT NULL CHECK (jsonb_typeof(policy)='object')
);
CREATE INDEX smart_keys_owner ON leyia.smart_keys(user_id) WHERE enabled;
CREATE TABLE leyia.smart_key_groups (
  key_id bigint NOT NULL REFERENCES leyia.smart_keys(key_id) ON DELETE CASCADE,
  group_id bigint NOT NULL,
  PRIMARY KEY (key_id,group_id)
);
CREATE TABLE leyia.routing_logs (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT now(),
  user_id bigint NOT NULL,
  key_id bigint NOT NULL,
  group_id bigint NOT NULL,
  model text NOT NULL,
  strategy text NOT NULL,
  reason text NOT NULL,
  status integer NOT NULL,
  effective_rate double precision NOT NULL,
  request_ref text NOT NULL,
  relative_saving double precision
);
CREATE INDEX routing_logs_key_time ON leyia.routing_logs(user_id,key_id,created_at DESC);
CREATE INDEX routing_logs_time ON leyia.routing_logs(created_at);
