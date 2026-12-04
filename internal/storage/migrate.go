package storage

const schemaV1 = `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS devices (
    id TEXT PRIMARY KEY,
    primary_mac TEXT,
    hostname TEXT,
    vendor TEXT,
    device_type TEXT NOT NULL DEFAULT 'unknown',
    confidence REAL NOT NULL DEFAULT 0,
    state TEXT NOT NULL DEFAULT 'discovered',
    first_seen DATETIME NOT NULL,
    last_seen DATETIME NOT NULL,
    last_online DATETIME,
    last_offline DATETIME,
    is_online BOOLEAN NOT NULL DEFAULT 0,
    is_manually_classified BOOLEAN NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS device_addresses (
    id TEXT PRIMARY KEY,
    device_id TEXT NOT NULL,
    interface_name TEXT,
    ip_address TEXT NOT NULL,
    mac_address TEXT,
    address_family INTEGER NOT NULL,
    first_seen DATETIME NOT NULL,
    last_seen DATETIME NOT NULL,
    FOREIGN KEY(device_id) REFERENCES devices(id)
);

CREATE TABLE IF NOT EXISTS presence_sessions (
    id TEXT PRIMARY KEY,
    device_id TEXT NOT NULL,
    connected_at DATETIME NOT NULL,
    disconnected_at DATETIME,
    FOREIGN KEY(device_id) REFERENCES devices(id)
);

CREATE TABLE IF NOT EXISTS device_events (
    id TEXT PRIMARY KEY,
    device_id TEXT,
    event_type TEXT NOT NULL,
    timestamp DATETIME NOT NULL,
    metadata TEXT,
    FOREIGN KEY(device_id) REFERENCES devices(id)
);

CREATE TABLE IF NOT EXISTS network_interfaces (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    mac_address TEXT,
    is_active BOOLEAN NOT NULL DEFAULT 0,
    last_seen DATETIME,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_devices_mac ON devices(primary_mac);
CREATE INDEX IF NOT EXISTS idx_addresses_ip ON device_addresses(ip_address);
CREATE INDEX IF NOT EXISTS idx_addresses_mac ON device_addresses(mac_address);
CREATE INDEX IF NOT EXISTS idx_addresses_device ON device_addresses(device_id);
CREATE INDEX IF NOT EXISTS idx_events_time ON device_events(timestamp);
CREATE INDEX IF NOT EXISTS idx_events_device ON device_events(device_id);
CREATE INDEX IF NOT EXISTS idx_sessions_time ON presence_sessions(connected_at);
CREATE INDEX IF NOT EXISTS idx_sessions_device ON presence_sessions(device_id);
`

const schemaV2 = `
ALTER TABLE devices ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN aliases TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN group_name TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN merged_into TEXT NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS mac_merges (
    mac TEXT PRIMARY KEY,
    device_id TEXT NOT NULL,
    FOREIGN KEY(device_id) REFERENCES devices(id)
);
`
