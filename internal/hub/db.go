package hub

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/koaleygroup/nethra/internal/model"
	"github.com/koaleygroup/nethra/internal/storage"

	_ "modernc.org/sqlite"
)

// DB is the hub copy of agent inventories.
type DB struct {
	db       *sql.DB
	postgres bool
}

// Open creates or migrates a SQLite hub database.
func Open(path string) (*DB, error) {
	return OpenDriver("sqlite", path)
}

// OpenDriver opens the hub database. driver is "sqlite" or "pgx".
// A SQLite dsn is a file path. A pgx dsn is a Postgres URL.
// Agents do not use this; their inventory stays in SQLite.
func OpenDriver(driver, dsn string) (*DB, error) {
	postgres := driver == "pgx" || driver == "postgres"
	if postgres {
		driver = "pgx"
	} else {
		driver = "sqlite"
		resolved, err := storage.Resolve(dsn)
		if err != nil {
			return nil, err
		}
		dsn = "file:" + resolved + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
	}
	sqlDB, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	if postgres {
		sqlDB.SetMaxOpenConns(8)
	} else {
		sqlDB.SetMaxOpenConns(1)
	}
	db := &DB{db: sqlDB, postgres: postgres}
	if err := db.migrate(); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return db, nil
}

func (d *DB) migrate() error {
	for _, stmt := range strings.Split(hubSchema, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := d.exec(stmt); err != nil {
			return fmt.Errorf("migrate hub: %w", err)
		}
	}
	return nil
}

func (d *DB) exec(query string, args ...any) (sql.Result, error) {
	return d.db.Exec(d.sql(query), args...)
}

func (d *DB) query(query string, args ...any) (*sql.Rows, error) {
	return d.db.Query(d.sql(query), args...)
}

func (d *DB) queryRow(query string, args ...any) *sql.Row {
	return d.db.QueryRow(d.sql(query), args...)
}

func (d *DB) sql(query string) string {
	if d == nil || !d.postgres {
		return query
	}
	var b strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			fmt.Fprintf(&b, "$%d", n)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Close releases the database.
func (d *DB) Close() error {
	if d == nil || d.db == nil {
		return nil
	}
	return d.db.Close()
}

const hubSchema = `
CREATE TABLE IF NOT EXISTS agents (
    id TEXT PRIMARY KEY,
    name TEXT,
    version TEXT,
    networks TEXT,
    last_seen TEXT
);
CREATE TABLE IF NOT EXISTS devices (
    agent_id TEXT NOT NULL,
    id TEXT NOT NULL,
    payload TEXT NOT NULL,
    PRIMARY KEY (agent_id, id)
);
CREATE TABLE IF NOT EXISTS events (
    agent_id TEXT NOT NULL,
    id TEXT NOT NULL,
    event_type TEXT,
    device_id TEXT,
    timestamp TEXT,
    payload TEXT,
    PRIMARY KEY (agent_id, id)
);
`

// Register upserts an agent.
func (d *DB) Register(reg Registration, at time.Time) error {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	_, err := d.exec(`INSERT INTO agents(id, name, version, networks, last_seen) VALUES (?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET name = excluded.name, version = excluded.version, networks = excluded.networks, last_seen = excluded.last_seen`,
		reg.Agent.ID, reg.Agent.Name, reg.Agent.Version, strings.Join(reg.Networks, ","), at.UTC().Format(time.RFC3339Nano))
	return err
}

// Heartbeat updates last_seen.
func (d *DB) Heartbeat(id string, at time.Time) error {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	res, err := d.exec(`UPDATE agents SET last_seen = ? WHERE id = ?`, at.UTC().Format(time.RFC3339Nano), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("unknown agent %s", id)
	}
	return nil
}

// Ingest copies devices and events. Duplicate event ids are ignored.
func (d *DB) Ingest(agentID string, devices []model.Device, events []model.Event) (string, error) {
	tx, err := d.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var cursor string
	for _, device := range devices {
		device.AgentID = agentID
		local := device.ID
		device.ID = agentID + "|" + local
		encoded, err := json.Marshal(device)
		if err != nil {
			return "", err
		}
		if _, err := tx.Exec(d.sql(`INSERT INTO devices(agent_id, id, payload) VALUES (?, ?, ?)
ON CONFLICT(agent_id, id) DO UPDATE SET payload = excluded.payload`), agentID, local, string(encoded)); err != nil {
			return "", err
		}
	}
	for _, event := range events {
		event.DeviceID = prefixID(agentID, event.DeviceID)
		encoded, err := json.Marshal(event)
		if err != nil {
			return "", err
		}
		if _, err := tx.Exec(d.sql(`INSERT INTO events(agent_id, id, event_type, device_id, timestamp, payload) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(agent_id, id) DO NOTHING`), agentID, event.ID, event.Type, event.DeviceID, event.Timestamp.UTC().Format(time.RFC3339Nano), string(encoded)); err != nil {
			return "", err
		}
		cursor = event.ID
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return cursor, nil
}

// Agents lists registered agents.
func (d *DB) Agents() ([]Agent, error) {
	rows, err := d.query(`SELECT id, name, version, last_seen FROM agents ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Agent
	for rows.Next() {
		var agent Agent
		var seen sql.NullString
		if err := rows.Scan(&agent.ID, &agent.Name, &agent.Version, &seen); err != nil {
			return nil, err
		}
		if seen.Valid {
			agent.SeenAt, _ = time.Parse(time.RFC3339Nano, seen.String)
		}
		out = append(out, agent)
	}
	return out, rows.Err()
}

// Devices returns the copied inventory. agentID empty means all agents.
func (d *DB) Devices(agentID string) ([]model.Device, error) {
	query := `SELECT payload FROM devices`
	var args []any
	if agentID != "" {
		query += ` WHERE agent_id = ?`
		args = append(args, agentID)
	}
	query += ` ORDER BY id`
	rows, err := d.query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPayloads[model.Device](rows)
}

// Device returns one copied device by its hub id (agent/local).
func (d *DB) Device(id string) (model.Device, error) {
	agentID, local, ok := strings.Cut(id, "|")
	if !ok {
		return model.Device{}, model.ErrNotFound
	}
	var payload string
	err := d.queryRow(`SELECT payload FROM devices WHERE agent_id = ? AND id = ?`, agentID, local).Scan(&payload)
	if err == sql.ErrNoRows {
		return model.Device{}, model.ErrNotFound
	}
	if err != nil {
		return model.Device{}, err
	}
	var device model.Device
	if err := json.Unmarshal([]byte(payload), &device); err != nil {
		return model.Device{}, err
	}
	return device, nil
}

// Events returns copied events.
func (d *DB) Events(agentID, deviceID, kind string, limit int) ([]model.Event, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	var where []string
	var args []any
	if agentID != "" {
		where = append(where, "agent_id = ?")
		args = append(args, agentID)
	}
	if deviceID != "" {
		where = append(where, "device_id = ?")
		args = append(args, deviceID)
	}
	if kind != "" {
		where = append(where, "event_type = ?")
		args = append(args, kind)
	}
	query := `SELECT payload FROM events`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY timestamp LIMIT ?"
	args = append(args, limit)
	rows, err := d.query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPayloads[model.Event](rows)
}

// Activity counts copied events by type.
func (d *DB) Activity() ([]model.ActivityCount, error) {
	rows, err := d.query(`SELECT event_type, COUNT(*) FROM events GROUP BY event_type ORDER BY COUNT(*) DESC, event_type`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ActivityCount{}
	for rows.Next() {
		var item model.ActivityCount
		var n int64
		if err := rows.Scan(&item.Type, &n); err != nil {
			return nil, err
		}
		item.Count = int(n)
		out = append(out, item)
	}
	return out, rows.Err()
}

func prefixID(agentID, id string) string {
	if id == "" || strings.Contains(id, "|") {
		return id
	}
	return agentID + "|" + id
}

func scanPayloads[T any](rows *sql.Rows) ([]T, error) {
	var out []T
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var item T
		if err := json.Unmarshal([]byte(payload), &item); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
