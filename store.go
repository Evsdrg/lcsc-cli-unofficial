package main

import (
	"bytes"
	"container/list"
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Store 是基于 SQLite 的缓存/归档存储。缓存过期后不删除（归档），
// 由上层根据 stale_mode 决定「返回旧数据+提醒」还是「拉新」。
// archive_enabled=false 时退化为进程内内存缓存（仅本次运行有效）。
type Store struct {
	mu        sync.Mutex
	db        *sql.DB
	enabled   bool
	ttl       time.Duration
	staleMode string
	mem       map[string]*list.Element
	order     list.List // front is most recently used
	memBytes  int
}

const (
	memoryCacheBytes = 16 << 20
	memoryCacheItems = 512
)

type memoryCacheEntry struct {
	key string
	CacheEntry
}

// CacheEntry 是缓存项；ExpiresAt 过后即视为过期但数据仍保留。
type CacheEntry struct {
	Body      []byte
	FetchedAt int64
	ExpiresAt int64
}

func dbPath() string { return filepath.Join(configDir(), "cache.db") }

// OpenStore 打开数据库。archive_enabled=false 时退化为内存缓存（不落盘）。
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

// Enabled 表示是否有缓存能力（SQLite 或内存）。
func (s *Store) Enabled() bool { return s != nil }

// Archive 表示是否使用 SQLite 落盘归档（archive_enabled）。
func (s *Store) Archive() bool { return s != nil && s.enabled }

// Get 返回缓存项（无论是否过期），found 表示是否存在。
func (s *Store) Get(key string) (CacheEntry, bool) {
	if s == nil {
		return CacheEntry{}, false
	}
	if !s.enabled {
		s.mu.Lock()
		defer s.mu.Unlock()
		e := s.mem[key]
		if e == nil {
			return CacheEntry{}, false
		}
		s.order.MoveToFront(e)
		return e.Value.(memoryCacheEntry).CacheEntry, true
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
	if s == nil {
		return
	}
	now := time.Now()
	if !s.enabled {
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(body) > memoryCacheBytes {
			return
		}
		if s.mem == nil {
			s.mem = make(map[string]*list.Element)
		}
		if old := s.mem[key]; old != nil {
			s.evictMemory(old)
		}
		for s.memBytes+len(body) > memoryCacheBytes || len(s.mem) >= memoryCacheItems {
			s.evictMemory(s.order.Back())
		}
		// Copy the response so the cache does not retain spare buffer capacity.
		e := CacheEntry{Body: bytes.Clone(body), FetchedAt: now.Unix(), ExpiresAt: now.Add(ttl).Unix()}
		s.mem[key] = s.order.PushFront(memoryCacheEntry{key: key, CacheEntry: e})
		s.memBytes += len(e.Body)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.db.Exec(`INSERT INTO cache(k, body, fetched_at, expires_at) VALUES(?,?,?,?)
		ON CONFLICT(k) DO UPDATE SET body=excluded.body, fetched_at=excluded.fetched_at, expires_at=excluded.expires_at`,
		key, body, now.Unix(), now.Add(ttl).Unix())
}

func (s *Store) evictMemory(element *list.Element) {
	entry := s.order.Remove(element).(memoryCacheEntry)
	delete(s.mem, entry.key)
	s.memBytes -= len(entry.Body)
}

// Stats 返回总条数与其中仍在有效期内的条数（仅 SQLite 归档模式）。
func (s *Store) Stats() (total, fresh int) {
	if s == nil || !s.enabled || s.db == nil {
		return 0, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM cache`).Scan(&total)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM cache WHERE expires_at > ?`, time.Now().Unix()).Scan(&fresh)
	return
}

func (s *Store) Clear() error {
	if s == nil {
		return nil
	}
	if !s.enabled {
		s.mu.Lock()
		s.mem = nil
		s.order.Init()
		s.memBytes = 0
		s.mu.Unlock()
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.Exec(`DELETE FROM cache`); err != nil {
		return err
	}
	// 回收磁盘空间（DELETE 不会自动缩小文件）。
	_, err := s.db.Exec(`VACUUM`)
	return err
}

func (s *Store) Close() {
	if s != nil && s.db != nil {
		_ = s.db.Close()
	}
}
