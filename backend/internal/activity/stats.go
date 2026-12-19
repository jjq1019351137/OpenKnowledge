package activity

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Action categories for the developer calendar (must derive from real logs).
const (
	CatDocumentCreate = "document_create"
	CatDocumentUpdate = "document_update"
	CatAttachment     = "attachment_create"
	CatOrganize       = "organize"
	CatExport         = "export"
	CatOther          = "other"
)

func Categorize(action string) string {
	switch action {
	case "document.create":
		return CatDocumentCreate
	case "document.update", "document.favorite", "document.unfavorite":
		return CatDocumentUpdate
	case "attachment.create":
		return CatAttachment
	case "tag.create", "tag.update", "tag.move", "tag.delete",
		"document.tags", "collection.organize", "relation.create":
		return CatOrganize
	case "export.run":
		return CatExport
	default:
		return CatOther
	}
}

type DayCount struct {
	Date  string         `json:"date"`
	Total int            `json:"total"`
	ByCat map[string]int `json:"by_category"`
}

type HeatmapResult struct {
	Year  int        `json:"year"`
	Days  []DayCount `json:"days"`
	Total int        `json:"total"`
}

type SummaryResult struct {
	From             string         `json:"from"`
	To               string         `json:"to"`
	Total            int            `json:"total"`
	ByCategory       map[string]int `json:"by_category"`
	ByAction         map[string]int `json:"by_action"`
	ActiveDays       int            `json:"active_days"`
	CurrentStreak    int            `json:"current_streak"`
	LongestStreak    int            `json:"longest_streak"`
	GrowthByDay      []DayCount     `json:"growth_by_day"`
	DocumentCreates  int            `json:"document_creates"`
	DocumentUpdates  int            `json:"document_updates"`
	AttachmentCreates int           `json:"attachment_creates"`
	OrganizeCount    int            `json:"organize_count"`
	ExportCount      int            `json:"export_count"`
}

type LogEntry struct {
	ID         string  `json:"id"`
	DeviceID   *string `json:"device_id"`
	Action     string  `json:"action"`
	EntityType *string `json:"entity_type"`
	EntityID   *string `json:"entity_id"`
	Metadata   *string `json:"metadata_json"`
	CreatedAt  string  `json:"created_at"`
	Category   string  `json:"category"`
}

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Heatmap(ctx context.Context, year int) (HeatmapResult, error) {
	if year < 1970 {
		year = time.Now().UTC().Year()
	}
	from := fmt.Sprintf("%04d-01-01T00:00:00Z", year)
	to := fmt.Sprintf("%04d-12-31T23:59:59Z", year)
	rows, err := s.db.QueryContext(ctx, `
SELECT substr(created_at, 1, 10) AS d, action, COUNT(1)
FROM activity_logs
WHERE created_at >= ? AND created_at <= ?
GROUP BY d, action
ORDER BY d ASC`, from, to)
	if err != nil {
		return HeatmapResult{}, err
	}
	defer rows.Close()

	byDay := map[string]*DayCount{}
	total := 0
	for rows.Next() {
		var day, action string
		var n int
		if err := rows.Scan(&day, &action, &n); err != nil {
			return HeatmapResult{}, err
		}
		dc, ok := byDay[day]
		if !ok {
			dc = &DayCount{Date: day, ByCat: map[string]int{}}
			byDay[day] = dc
		}
		cat := Categorize(action)
		dc.ByCat[cat] += n
		dc.Total += n
		total += n
	}
	if err := rows.Err(); err != nil {
		return HeatmapResult{}, err
	}

	// Fill full year days for stable UI (zeros included).
	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)
	var days []DayCount
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		if dc, ok := byDay[key]; ok {
			days = append(days, *dc)
		} else {
			days = append(days, DayCount{Date: key, Total: 0, ByCat: map[string]int{}})
		}
	}
	return HeatmapResult{Year: year, Days: days, Total: total}, nil
}

func (s *Store) Summary(ctx context.Context, from, to string) (SummaryResult, error) {
	from, to, err := normalizeRange(from, to)
	if err != nil {
		return SummaryResult{}, err
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT substr(created_at, 1, 10) AS d, action, COUNT(1)
FROM activity_logs
WHERE created_at >= ? AND created_at <= ?
GROUP BY d, action
ORDER BY d ASC`, from, to)
	if err != nil {
		return SummaryResult{}, err
	}
	defer rows.Close()

	res := SummaryResult{
		From:       from,
		To:         to,
		ByCategory: map[string]int{},
		ByAction:   map[string]int{},
	}
	byDay := map[string]*DayCount{}
	active := map[string]bool{}

	for rows.Next() {
		var day, action string
		var n int
		if err := rows.Scan(&day, &action, &n); err != nil {
			return SummaryResult{}, err
		}
		res.ByAction[action] += n
		cat := Categorize(action)
		res.ByCategory[cat] += n
		res.Total += n
		active[day] = true
		dc, ok := byDay[day]
		if !ok {
			dc = &DayCount{Date: day, ByCat: map[string]int{}}
			byDay[day] = dc
		}
		dc.ByCat[cat] += n
		dc.Total += n
	}
	if err := rows.Err(); err != nil {
		return SummaryResult{}, err
	}

	res.ActiveDays = len(active)
	res.DocumentCreates = res.ByCategory[CatDocumentCreate]
	res.DocumentUpdates = res.ByCategory[CatDocumentUpdate]
	res.AttachmentCreates = res.ByCategory[CatAttachment]
	res.OrganizeCount = res.ByCategory[CatOrganize]
	res.ExportCount = res.ByCategory[CatExport]

	keys := make([]string, 0, len(byDay))
	for k := range byDay {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		res.GrowthByDay = append(res.GrowthByDay, *byDay[k])
	}
	res.CurrentStreak, res.LongestStreak = computeStreaks(active, time.Now().UTC())
	return res, nil
}

func (s *Store) ListLogs(ctx context.Context, page, pageSize int, action string) ([]LogEntry, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	where := []string{"1=1"}
	args := []any{}
	if action != "" {
		where = append(where, "action = ?")
		args = append(args, action)
	}
	wsql := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM activity_logs WHERE `+wsql, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := fmt.Sprintf(`
SELECT id, device_id, action, entity_type, entity_id, metadata_json, created_at
FROM activity_logs WHERE %s
ORDER BY created_at DESC
LIMIT ? OFFSET ?`, wsql)
	args2 := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.db.QueryContext(ctx, q, args2...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []LogEntry
	for rows.Next() {
		var e LogEntry
		var dev, et, eid, meta sql.NullString
		if err := rows.Scan(&e.ID, &dev, &e.Action, &et, &eid, &meta, &e.CreatedAt); err != nil {
			return nil, 0, err
		}
		if dev.Valid {
			e.DeviceID = &dev.String
		}
		if et.Valid {
			e.EntityType = &et.String
		}
		if eid.Valid {
			e.EntityID = &eid.String
		}
		if meta.Valid {
			e.Metadata = &meta.String
		}
		e.Category = Categorize(e.Action)
		out = append(out, e)
	}
	if out == nil {
		out = []LogEntry{}
	}
	return out, total, rows.Err()
}

func normalizeRange(from, to string) (string, string, error) {
	now := time.Now().UTC()
	if to == "" {
		to = now.Format(time.RFC3339)
	}
	if from == "" {
		from = now.AddDate(0, -1, 0).Format(time.RFC3339)
	}
	// Accept date-only.
	if len(from) == 10 {
		from += "T00:00:00Z"
	}
	if len(to) == 10 {
		to += "T23:59:59Z"
	}
	if _, err := time.Parse(time.RFC3339, from); err != nil {
		return "", "", fmt.Errorf("invalid from")
	}
	if _, err := time.Parse(time.RFC3339, to); err != nil {
		return "", "", fmt.Errorf("invalid to")
	}
	return from, to, nil
}

func computeStreaks(active map[string]bool, now time.Time) (current, longest int) {
	if len(active) == 0 {
		return 0, 0
	}
	// Current streak: consecutive days ending today or yesterday (UTC date).
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if !active[day.Format("2006-01-02")] {
		day = day.AddDate(0, 0, -1)
	}
	for {
		key := day.Format("2006-01-02")
		if !active[key] {
			break
		}
		current++
		day = day.AddDate(0, 0, -1)
	}

	keys := make([]string, 0, len(active))
	for k := range active {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	run := 0
	var prev time.Time
	for i, k := range keys {
		t, err := time.Parse("2006-01-02", k)
		if err != nil {
			continue
		}
		if i == 0 || t.Equal(prev.AddDate(0, 0, 1)) {
			run++
		} else {
			run = 1
		}
		if run > longest {
			longest = run
		}
		prev = t
	}
	return current, longest
}

// ParseYear helps handlers.
func ParseYear(s string) int {
	y, err := strconv.Atoi(s)
	if err != nil || y < 1970 {
		return time.Now().UTC().Year()
	}
	return y
}
