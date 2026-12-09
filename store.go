package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Store 是基于 SQLite 的缓存/归档存储。缓存过期后不删除（归档），
// 由上层根据 stale_mode 决定「返回旧数据+提醒」还是「拉新」。
type Store struct {
	mu        sync.Mutex
	db        *sql.DB
	enabled   bool
	ttl       time.Duration
	staleMode string
}

// CacheEntry 是缓存项；ExpiresAt 过后即视为过期但数据仍保留。
type CacheEntry struct {
	Body      []byte
	FetchedAt int64
	ExpiresAt int64
}

func dbPath() string { return filepath.Join(configDir(), "cache.db") }

// OpenStore 打开数据库。archive_enabled=false 时不落盘（enabled=false，get 恒 miss）。
func OpenStore(cfg Config) *Store {
	s := &Store{enabled: cfg.ArchiveEnabled, ttl: time.Duration(cfg.TTLHours * float64(time.Hour)), staleMode: cfg.StaleMode}
	if !s.enabled {
		return s
	}
	if err := os.MkdirAll(filepath.Dir(dbPath()), 0o700); err != nil {
		s.enabled = false
		return s
	}
	db, err := sql.Open("sqlite", dbPath())
	if err != nil {
		s.enabled = false
		return s
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA busy_timeout=3000; PRAGMA journal_mode=WAL;`); err != nil {
		db.Close()
		s.enabled = false
		return s
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS cache(
		k TEXT PRIMARY KEY,
		body BLOB NOT NULL,
		fetched_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL
	)`); err != nil {
		db.Close()
		s.enabled = false
		return s
	}
	s.db = db
	return s
}

func (s *Store) Enabled() bool { return s != nil && s.enabled }

// Get 返回缓存项（无论是否过期），found 表示是否存在。
func (s *Store) Get(key string) (CacheEntry, bool) {
	if !s.Enabled() {
		return CacheEntry{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var e CacheEntry
	err := s.db.QueryRow(`SELECT body, fetched_at, expires_at FROM cache WHERE k=?`, key).
		Scan(&e.Body, &e.FetchedAt, &e.ExpiresAt)
	if err != nil {
		return CacheEntry{}, false
	}
	return e, true
}

func (s *Store) Put(key string, body []byte, ttl time.Duration) {
	if !s.Enabled() {
		return
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.db.Exec(`INSERT INTO cache(k, body, fetched_at, expires_at) VALUES(?,?,?,?)
		ON CONFLICT(k) DO UPDATE SET body=excluded.body, fetched_at=excluded.fetched_at, expires_at=excluded.expires_at`,
		key, body, now.Unix(), now.Add(ttl).Unix())
}

// Stats 返回总条数与其中仍在有效期内的条数。
func (s *Store) Stats() (total, fresh int) {
	if !s.Enabled() {
		return 0, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM cache`).Scan(&total)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM cache WHERE expires_at > ?`, time.Now().Unix()).Scan(&fresh)
	return
}

func (s *Store) Clear() error {
	if !s.Enabled() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM cache`)
	return err
}

func (s *Store) Close() {
	if s != nil && s.db != nil {
		_ = s.db.Close()
	}
}
