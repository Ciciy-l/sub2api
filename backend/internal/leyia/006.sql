-- No credentials, policy copies or response bodies are retained here.
CREATE TABLE leyia.smart_creations (
    user_id bigint NOT NULL,
    request_id uuid NOT NULL,
    body_hash bytea NOT NULL,
    key_id bigint NOT NULL,
    PRIMARY KEY (user_id, request_id)
);
ALTER TABLE leyia.routing_logs ADD COLUMN session_tag text;
