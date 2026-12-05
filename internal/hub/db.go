package hub

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/koaleygroup/nethra/internal/model"
	"github.com/koaleygroup/nethra/internal/storage"

	_ "modernc.org/sqlite"
)

// DB is the hub copy of agent inventories and admin auth state.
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
	for _, stmt := range hubAlters {
		_, _ = d.exec(stmt)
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
    last_seen TEXT,
    location TEXT,
    description TEXT,
    created_by TEXT,
    created_at TEXT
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
CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS agent_tokens (
    id TEXT PRIMARY KEY,
    agent_id TEXT NOT NULL,
    token_prefix TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    created_at TEXT NOT NULL,
    revoked_at TEXT,
    last_used_at TEXT
);
CREATE TABLE IF NOT EXISTS user_agents (
    user_id TEXT NOT NULL,
    agent_id TEXT NOT NULL,
    PRIMARY KEY (user_id, agent_id)
);
`

var hubAlters = []string{
	`ALTER TABLE agents ADD COLUMN location TEXT`,
	`ALTER TABLE agents ADD COLUMN description TEXT`,
	`ALTER TABLE agents ADD COLUMN created_by TEXT`,
	`ALTER TABLE agents ADD COLUMN created_at TEXT`,
}

// UserCount returns how many dashboard users exist.
func (d *DB) UserCount() (int, error) {
	var n int
	err := d.queryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// BootstrapAdmin creates the first admin when the user table is empty.
func (d *DB) BootstrapAdmin(username, password string) error {
	username = strings.TrimSpace(username)
	password = strings.TrimSpace(password)
	if username == "" || password == "" {
		return errors.New("bootstrap username and password are required")
	}
	n, err := d.UserCount()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err = d.CreateUser(username, password, RoleAdmin)
	return err
}

// CreateUser inserts a dashboard user.
func (d *DB) CreateUser(username, password, role string) (User, error) {
	username = strings.TrimSpace(username)
	role = strings.TrimSpace(role)
	if username == "" || password == "" {
		return User{}, errors.New("username and password are required")
	}
	if role != RoleAdmin && role != RoleUser {
		return User{}, fmt.Errorf("unsupported role %q", role)
	}
	hash, err := hashPassword(password)
	if err != nil {
		return User{}, err
	}
	id, err := newID("usr_")
	if err != nil {
		return User{}, err
	}
	now := time.Now().UTC()
	_, err = d.exec(`INSERT INTO users(id, username, password_hash, role, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, username, hash, role, now.Format(time.RFC3339Nano))
	if err != nil {
		return User{}, err
	}
	return User{ID: id, Username: username, Role: role, CreatedAt: now}, nil
}

// AuthenticateUser verifies username/password and returns the user.
func (d *DB) AuthenticateUser(username, password string) (User, error) {
	var user User
	var hash string
	var created string
	err := d.queryRow(`SELECT id, username, password_hash, role, created_at FROM users WHERE username = ?`, strings.TrimSpace(username)).
		Scan(&user.ID, &user.Username, &hash, &user.Role, &created)
	if err == sql.ErrNoRows {
		return User{}, errors.New("invalid credentials")
	}
	if err != nil {
		return User{}, err
	}
	if !checkPassword(hash, password) {
		return User{}, errors.New("invalid credentials")
	}
	user.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return user, nil
}

// CreateSession stores a new session for the user.
func (d *DB) CreateSession(userID string, at time.Time) (string, time.Time, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	id, err := newSessionID()
	if err != nil {
		return "", time.Time{}, err
	}
	expires := at.UTC().Add(sessionTTL)
	_, err = d.exec(`INSERT INTO sessions(id, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		id, userID, expires.Format(time.RFC3339Nano), at.UTC().Format(time.RFC3339Nano))
	return id, expires, err
}

// DeleteSession removes a session.
func (d *DB) DeleteSession(id string) error {
	_, err := d.exec(`DELETE FROM sessions WHERE id = ?`, id)
	return err
}

// UserBySession returns the user for a valid session cookie value.
func (d *DB) UserBySession(sessionID string, at time.Time) (User, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	var user User
	var created, expires string
	err := d.queryRow(`SELECT u.id, u.username, u.role, u.created_at, s.expires_at
FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.id = ?`, sessionID).
		Scan(&user.ID, &user.Username, &user.Role, &created, &expires)
	if err == sql.ErrNoRows {
		return User{}, errors.New("unauthorized")
	}
	if err != nil {
		return User{}, err
	}
	exp, err := time.Parse(time.RFC3339Nano, expires)
	if err != nil || !exp.After(at.UTC()) {
		_ = d.DeleteSession(sessionID)
		return User{}, errors.New("unauthorized")
	}
	user.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return user, nil
}

// ListUsers returns all dashboard users.
func (d *DB) ListUsers() ([]User, error) {
	rows, err := d.query(`SELECT id, username, role, created_at FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var user User
		var created string
		if err := rows.Scan(&user.ID, &user.Username, &user.Role, &created); err != nil {
			return nil, err
		}
		user.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, user)
	}
	return out, rows.Err()
}

// BindAgent grants a user access to an agent.
func (d *DB) BindAgent(userID, agentID string) error {
	_, err := d.exec(`INSERT INTO user_agents(user_id, agent_id) VALUES (?, ?)
ON CONFLICT(user_id, agent_id) DO NOTHING`, userID, agentID)
	return err
}

// UnbindAgent removes a user↔agent binding.
func (d *DB) UnbindAgent(userID, agentID string) error {
	_, err := d.exec(`DELETE FROM user_agents WHERE user_id = ? AND agent_id = ?`, userID, agentID)
	return err
}

// UserCanAccess reports whether the user may see the agent.
func (d *DB) UserCanAccess(user User, agentID string) (bool, error) {
	if user.Role == RoleAdmin {
		return true, nil
	}
	var n int
	err := d.queryRow(`SELECT COUNT(*) FROM user_agents WHERE user_id = ? AND agent_id = ?`, user.ID, agentID).Scan(&n)
	return n > 0, err
}

// BoundAgentIDs returns agent ids the user may access. Admins get nil meaning all.
func (d *DB) BoundAgentIDs(user User) ([]string, error) {
	if user.Role == RoleAdmin {
		return nil, nil
	}
	rows, err := d.query(`SELECT agent_id FROM user_agents WHERE user_id = ? ORDER BY agent_id`, user.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// CreateAgent provisions an agent and binds it to the creating user.
func (d *DB) CreateAgent(name, location, description, id, createdBy string, at time.Time) (Agent, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return Agent{}, errors.New("name is required")
	}
	agentID, err := ensureAgentID(id, name)
	if err != nil {
		return Agent{}, err
	}
	_, err = d.exec(`INSERT INTO agents(id, name, version, networks, last_seen, location, description, created_by, created_at)
VALUES (?, ?, '', '', '', ?, ?, ?, ?)`,
		agentID, name, strings.TrimSpace(location), strings.TrimSpace(description), createdBy, at.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return Agent{}, err
	}
	if createdBy != "" {
		if err := d.BindAgent(createdBy, agentID); err != nil {
			return Agent{}, err
		}
	}
	return Agent{
		ID: agentID, Name: name, Location: strings.TrimSpace(location),
		Description: strings.TrimSpace(description), CreatedAt: at.UTC(),
	}, nil
}

// MintAgentToken creates a push-only API key for an agent.
func (d *DB) MintAgentToken(agentID string, at time.Time) (MintedToken, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	var exists int
	if err := d.queryRow(`SELECT COUNT(*) FROM agents WHERE id = ?`, agentID).Scan(&exists); err != nil {
		return MintedToken{}, err
	}
	if exists == 0 {
		return MintedToken{}, fmt.Errorf("unknown agent %s", agentID)
	}
	key, prefix, err := newPushKey()
	if err != nil {
		return MintedToken{}, err
	}
	id, err := newID("tok_")
	if err != nil {
		return MintedToken{}, err
	}
	_, err = d.exec(`INSERT INTO agent_tokens(id, agent_id, token_prefix, token_hash, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, agentID, prefix, hashToken(key), at.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return MintedToken{}, err
	}
	return MintedToken{
		Token: AgentToken{ID: id, AgentID: agentID, Prefix: prefix, CreatedAt: at.UTC()},
		Key:   key,
	}, nil
}

// RevokeAgentToken marks a token revoked.
func (d *DB) RevokeAgentToken(agentID, tokenID string, at time.Time) error {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	res, err := d.exec(`UPDATE agent_tokens SET revoked_at = ? WHERE id = ? AND agent_id = ? AND revoked_at IS NULL`,
		at.UTC().Format(time.RFC3339Nano), tokenID, agentID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("unknown token %s", tokenID)
	}
	return nil
}

// ListAgentTokens returns non-secret token metadata for an agent.
func (d *DB) ListAgentTokens(agentID string) ([]AgentToken, error) {
	rows, err := d.query(`SELECT id, agent_id, token_prefix, created_at, revoked_at, last_used_at
FROM agent_tokens WHERE agent_id = ? ORDER BY created_at DESC`, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AgentToken
	for rows.Next() {
		var tok AgentToken
		var created string
		var revoked, used sql.NullString
		if err := rows.Scan(&tok.ID, &tok.AgentID, &tok.Prefix, &created, &revoked, &used); err != nil {
			return nil, err
		}
		tok.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		if revoked.Valid {
			t, _ := time.Parse(time.RFC3339Nano, revoked.String)
			tok.RevokedAt = &t
		}
		if used.Valid {
			t, _ := time.Parse(time.RFC3339Nano, used.String)
			tok.LastUsedAt = &t
		}
		out = append(out, tok)
	}
	return out, rows.Err()
}

// LookupPushToken resolves a bearer push key to its agent id.
func (d *DB) LookupPushToken(token string, at time.Time) (agentID, tokenID string, err error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", "", errors.New("unauthorized")
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	err = d.queryRow(`SELECT id, agent_id FROM agent_tokens WHERE token_hash = ? AND revoked_at IS NULL`, hashToken(token)).
		Scan(&tokenID, &agentID)
	if err == sql.ErrNoRows {
		return "", "", errors.New("unauthorized")
	}
	if err != nil {
		return "", "", err
	}
	_, _ = d.exec(`UPDATE agent_tokens SET last_used_at = ? WHERE id = ?`, at.UTC().Format(time.RFC3339Nano), tokenID)
	return agentID, tokenID, nil
}

// Announce updates version/networks/last_seen for an already provisioned agent.
func (d *DB) Announce(reg Registration, at time.Time) error {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	res, err := d.exec(`UPDATE agents SET version = ?, networks = ?, last_seen = ? WHERE id = ?`,
		reg.Agent.Version, strings.Join(reg.Networks, ","), at.UTC().Format(time.RFC3339Nano), reg.Agent.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("unknown agent %s", reg.Agent.ID)
	}
	return nil
}

// Register is kept for tests/compat; prefer CreateAgent + Announce.
func (d *DB) Register(reg Registration, at time.Time) error {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	_, err := d.exec(`INSERT INTO agents(id, name, version, networks, last_seen, location, description, created_by, created_at)
VALUES (?, ?, ?, ?, ?, '', '', '', ?)
ON CONFLICT(id) DO UPDATE SET name = excluded.name, version = excluded.version, networks = excluded.networks, last_seen = excluded.last_seen`,
		reg.Agent.ID, reg.Agent.Name, reg.Agent.Version, strings.Join(reg.Networks, ","), at.UTC().Format(time.RFC3339Nano), at.UTC().Format(time.RFC3339Nano))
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

// Agents lists provisioned agents. If agentIDs is non-nil, filter to that set.
func (d *DB) Agents(agentIDs []string) ([]Agent, error) {
	query := `SELECT id, name, version, networks, last_seen, location, description, created_at FROM agents`
	var args []any
	if agentIDs != nil {
		if len(agentIDs) == 0 {
			return []Agent{}, nil
		}
		placeholders := make([]string, len(agentIDs))
		for i, id := range agentIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		query += " WHERE id IN (" + strings.Join(placeholders, ",") + ")"
	}
	query += " ORDER BY name"
	rows, err := d.query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Agent
	for rows.Next() {
		var agent Agent
		var seen, created sql.NullString
		var networks sql.NullString
		var location, description sql.NullString
		if err := rows.Scan(&agent.ID, &agent.Name, &agent.Version, &networks, &seen, &location, &description, &created); err != nil {
			return nil, err
		}
		if networks.Valid && networks.String != "" {
			agent.Networks = strings.Split(networks.String, ",")
		}
		if location.Valid {
			agent.Location = location.String
		}
		if description.Valid {
			agent.Description = description.String
		}
		if seen.Valid {
			agent.SeenAt, _ = time.Parse(time.RFC3339Nano, seen.String)
		}
		if created.Valid {
			agent.CreatedAt, _ = time.Parse(time.RFC3339Nano, created.String)
		}
		out = append(out, agent)
	}
	return out, rows.Err()
}

// Devices returns the copied inventory. agentID empty means all agents unless filter is set.
func (d *DB) Devices(agentID string) ([]model.Device, error) {
	return d.DevicesFiltered(agentID, nil)
}

// DevicesFiltered returns devices, optionally limited to agentIDs (nil = all).
func (d *DB) DevicesFiltered(agentID string, agentIDs []string) ([]model.Device, error) {
	query := `SELECT payload FROM devices`
	var where []string
	var args []any
	if agentID != "" {
		where = append(where, "agent_id = ?")
		args = append(args, agentID)
	} else if agentIDs != nil {
		if len(agentIDs) == 0 {
			return []model.Device{}, nil
		}
		placeholders := make([]string, len(agentIDs))
		for i, id := range agentIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		where = append(where, "agent_id IN ("+strings.Join(placeholders, ",")+")")
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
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
	return d.EventsFiltered(agentID, deviceID, kind, limit, nil)
}

// EventsFiltered returns events, optionally limited to agentIDs (nil = all).
func (d *DB) EventsFiltered(agentID, deviceID, kind string, limit int, agentIDs []string) ([]model.Event, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	var where []string
	var args []any
	if agentID != "" {
		where = append(where, "agent_id = ?")
		args = append(args, agentID)
	} else if agentIDs != nil {
		if len(agentIDs) == 0 {
			return []model.Event{}, nil
		}
		placeholders := make([]string, len(agentIDs))
		for i, id := range agentIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		where = append(where, "agent_id IN ("+strings.Join(placeholders, ",")+")")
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
	return d.ActivityFiltered(nil)
}

// ActivityFiltered counts events, optionally limited to agentIDs (nil = all).
func (d *DB) ActivityFiltered(agentIDs []string) ([]model.ActivityCount, error) {
	query := `SELECT event_type, COUNT(*) FROM events`
	var args []any
	if agentIDs != nil {
		if len(agentIDs) == 0 {
			return []model.ActivityCount{}, nil
		}
		placeholders := make([]string, len(agentIDs))
		for i, id := range agentIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		query += " WHERE agent_id IN (" + strings.Join(placeholders, ",") + ")"
	}
	query += ` GROUP BY event_type ORDER BY COUNT(*) DESC, event_type`
	rows, err := d.query(query, args...)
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
