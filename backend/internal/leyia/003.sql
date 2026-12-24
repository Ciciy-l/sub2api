ALTER TABLE leyia.request_metrics
 DROP CONSTRAINT measured_value,
 ADD COLUMN upstream_request_body_bytes bigint CHECK (upstream_request_body_bytes >= 0),
 ADD CONSTRAINT has_observation CHECK (request_body_bytes IS NOT NULL OR upstream_attempts IS NOT NULL OR upstream_request_body_bytes IS NOT NULL);
