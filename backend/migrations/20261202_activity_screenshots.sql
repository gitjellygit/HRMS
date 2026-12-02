-- Screenshot capture is opt-in for each verified device and employee.
ALTER TABLE activity_agent_devices ADD COLUMN screenshot_enabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE activity_agent_devices ADD COLUMN screenshot_consent_at TIMESTAMPTZ;
CREATE TABLE activity_agent_screenshots (
 id BIGSERIAL PRIMARY KEY,
 device_id INTEGER NOT NULL REFERENCES activity_agent_devices(id),
 employee_id INTEGER NOT NULL REFERENCES employees(id),
 captured_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
 storage_key VARCHAR(120) NOT NULL UNIQUE,
 byte_size INTEGER NOT NULL CHECK (byte_size > 0 AND byte_size <= 1048576),
 expires_at TIMESTAMPTZ NOT NULL,
 CONSTRAINT screenshot_expiry_after_capture CHECK (expires_at > captured_at)
);
CREATE INDEX ix_activity_screenshots_device_recent ON activity_agent_screenshots(device_id,captured_at DESC);
CREATE INDEX ix_activity_screenshots_expiry ON activity_agent_screenshots(expires_at);
