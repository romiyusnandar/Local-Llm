package chat

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type TokenStats struct {
	Tokens int     `json:"tokens,omitempty"`
	TPS    float64 `json:"tps,omitempty"`
}

type Message struct {
	Role      string      `json:"role"` // "system", "user", "assistant"
	Content   string      `json:"content"`
	Reasoning string      `json:"reasoning,omitempty"`
	Stats     *TokenStats `json:"stats,omitempty"`
	CreatedAt int64       `json:"created_at"`
}

type Conversation struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Model     string    `json:"model,omitempty"`
	UpdatedAt int64     `json:"updated_at"`
	Messages  []Message `json:"messages"`
}

type Summary struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Model        string `json:"model,omitempty"`
	UpdatedAt    int64  `json:"updated_at"`
	MessageCount int    `json:"message_count"`
}

type Store struct {
	dir string
	mu  sync.RWMutex
}

func NewStore(dir string) *Store {
	_ = os.MkdirAll(dir, 0o755)
	return &Store{dir: dir}
}

func (s *Store) List() ([]Summary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	list := make([]Summary, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.dir, e.Name()))
		if err != nil {
			continue
		}
		var c Conversation
		if err := json.Unmarshal(b, &c); err != nil {
			continue
		}
		list = append(list, Summary{
			ID:           c.ID,
			Title:        c.Title,
			Model:        c.Model,
			UpdatedAt:    c.UpdatedAt,
			MessageCount: len(c.Messages),
		})
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].UpdatedAt > list[j].UpdatedAt
	})
	return list, nil
}

func (s *Store) Get(id string) (*Conversation, error) {
	if !isSafeID(id) {
		return nil, errors.New("invalid chat id")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	b, err := os.ReadFile(s.path(id))
	if err != nil {
		return nil, err
	}
	var c Conversation
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) Save(c *Conversation) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if c.ID == "" {
		c.ID = newID()
	}
	if !isSafeID(c.ID) {
		return errors.New("invalid chat id")
	}
	if c.Title == "" {
		c.Title = deriveTitle(c.Messages)
	}
	c.UpdatedAt = time.Now().UnixMilli()

	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path(c.ID) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(c.ID))
}

func (s *Store) Delete(id string) error {
	if !isSafeID(id) {
		return errors.New("invalid chat id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return os.Remove(s.path(id))
}

func (s *Store) path(id string) string {
	return filepath.Join(s.dir, id+".json")
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func isSafeID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func deriveTitle(msgs []Message) string {
	for _, m := range msgs {
		if m.Role == "user" {
			t := strings.TrimSpace(m.Content)
			if len(t) > 48 {
				t = t[:48] + "..."
			}
			if t != "" {
				return t
			}
		}
	}
	return "New Chat"
}
