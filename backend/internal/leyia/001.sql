CREATE TABLE leyia.request_metrics (
 usage_log_id bigint PRIMARY KEY,
 user_id bigint NOT NULL,
 request_body_bytes bigint NOT NULL CHECK (request_body_bytes >= 0),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX request_metrics_age ON leyia.request_metrics(created_at);
