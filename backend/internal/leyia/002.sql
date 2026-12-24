ALTER TABLE leyia.request_metrics
 ALTER COLUMN request_body_bytes DROP NOT NULL,
 ADD COLUMN upstream_attempts bigint CHECK (upstream_attempts > 0),
 ADD CONSTRAINT measured_value CHECK (request_body_bytes IS NOT NULL OR upstream_attempts IS NOT NULL);
