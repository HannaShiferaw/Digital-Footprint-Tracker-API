package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var errNotFound = errors.New("not found")

// Record is one account or service in the person's digital footprint:
// what the service is, what kind it is, what data it holds about them,
// and how risky that is.
type Record struct {
	ID         string `json:"id"`
	Service    string `json:"service"`
	Category   string `json:"category"`
	DataShared string `json:"data_shared"`
	Risk       string `json:"risk"`
	DateAdded  string `json:"date_added"`
	Notes      string `json:"notes"`
}

// Exposure is something bad that happened to a record: a breach, a leak,
// or data being shared in a way the person did not expect.
type Exposure struct {
	ID          string `json:"id"`
	RecordID    string `json:"record_id"`
	Date        string `json:"date"`
	Description string `json:"description"`
}

// Report is the summary the /report endpoint returns.
type Report struct {
	TotalRecords   int            `json:"total_records"`
	ByCategory     map[string]int `json:"by_category"`
	ByRisk         map[string]int `json:"by_risk"`
	TotalExposures int            `json:"total_exposures"`
	HighRisk       int            `json:"high_risk"`
	RecentExposure []Exposure     `json:"recent_exposures"`
}

// storeData is what gets written to the JSON file.
type storeData struct {
	Records   []Record   `json:"records"`
	Exposures []Exposure `json:"exposures"`
	NextID    int        `json:"next_id"`
	NextExpID int        `json:"next_exposure_id"`
}

// Store keeps the records and exposures in memory and saves them to a
// JSON file, so everything is still there after a restart.
type Store struct {
	mu        sync.Mutex
	path      string
	records   []Record
	exposures []Exposure
	nextID    int
	nextExpID int
}

func NewStore(path string) (*Store, error) {
	s := &Store{path: path, nextID: 1, nextExpID: 1}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			s.seed()
			return s, s.saveLocked()
		}
		return nil, err
	}
	if len(data) == 0 {
		s.seed()
		return s, s.saveLocked()
	}
	var saved storeData
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, err
	}
	s.records = saved.Records
	s.exposures = saved.Exposures
	s.nextID = saved.NextID
	s.nextExpID = saved.NextExpID
	if s.records == nil {
		s.records = []Record{}
	}
	if s.exposures == nil {
		s.exposures = []Exposure{}
	}
	return s, nil
}

// seed fills a fresh store with a few example records, so the app can
// be tried right away.
func (s *Store) seed() {
	s.records = []Record{
		{ID: "1", Service: "Facebook", Category: "social", DataShared: "name, email, photos, location", Risk: "high", DateAdded: "2024-03-10", Notes: "I joined years ago and it knows a lot about me."},
		{ID: "2", Service: "Gmail", Category: "email", DataShared: "email, contacts", Risk: "medium", DateAdded: "2023-01-15", Notes: "My main email account."},
		{ID: "3", Service: "Spotify", Category: "entertainment", DataShared: "email, listening history", Risk: "low", DateAdded: "2024-06-01", Notes: "Only my email and what I listen to."},
		{ID: "4", Service: "MyBank App", Category: "finance", DataShared: "name, ID number, phone", Risk: "high", DateAdded: "2023-11-20", Notes: "Banking app, so the data here is very sensitive."},
	}
	s.exposures = []Exposure{
		{ID: "1", RecordID: "1", Date: "2024-09-15", Description: "News reported that email addresses from this service were leaked in a breach."},
	}
	s.nextID = 5
	s.nextExpID = 2
}

func (s *Store) saveLocked() error {
	data := storeData{Records: s.records, Exposures: s.exposures, NextID: s.nextID, NextExpID: s.nextExpID}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) findRecord(id string) *Record {
	for i := range s.records {
		if s.records[i].ID == id {
			return &s.records[i]
		}
	}
	return nil
}

func validRisk(risk string) bool {
	return risk == "low" || risk == "medium" || risk == "high"
}

func validDate(date string) bool {
	if date == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", date)
	return err == nil
}

// Records returns all records, filtered by search text, category
// and risk when those are given.
func (s *Store) Records(q, category, risk string) []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	q = strings.ToLower(strings.TrimSpace(q))
	out := []Record{}
	for _, r := range s.records {
		if category != "" && !strings.EqualFold(r.Category, category) {
			continue
		}
		if risk != "" && !strings.EqualFold(r.Risk, risk) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(r.Service+" "+r.Category+" "+r.DataShared+" "+r.Notes), q) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (s *Store) Record(id string) (Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.findRecord(id)
	if r == nil {
		return Record{}, false
	}
	return *r, true
}

func (s *Store) CreateRecord(r Record) (Record, error) {
	if strings.TrimSpace(r.Service) == "" {
		return Record{}, errors.New("service is required")
	}
	if strings.TrimSpace(r.Category) == "" {
		return Record{}, errors.New("category is required")
	}
	if !validRisk(r.Risk) {
		return Record{}, errors.New("risk must be low, medium or high")
	}
	if !validDate(r.DateAdded) {
		return Record{}, errors.New("date_added must be a real date like 2024-03-10")
	}
	if r.DateAdded == "" {
		r.DateAdded = time.Now().Format("2006-01-02")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r.ID = itoa(s.nextID)
	s.nextID++
	s.records = append(s.records, r)
	return r, s.saveLocked()
}

func (s *Store) UpdateRecord(id string, r Record) (Record, error) {
	if strings.TrimSpace(r.Service) == "" {
		return Record{}, errors.New("service is required")
	}
	if strings.TrimSpace(r.Category) == "" {
		return Record{}, errors.New("category is required")
	}
	if !validRisk(r.Risk) {
		return Record{}, errors.New("risk must be low, medium or high")
	}
	if !validDate(r.DateAdded) {
		return Record{}, errors.New("date_added must be a real date like 2024-03-10")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.findRecord(id)
	if old == nil {
		return Record{}, errNotFound
	}
	r.ID = id
	if r.DateAdded == "" {
		r.DateAdded = old.DateAdded
	}
	*old = r
	return r, s.saveLocked()
}

func (s *Store) DeleteRecord(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.records {
		if s.records[i].ID == id {
			s.records = append(s.records[:i], s.records[i+1:]...)
			kept := []Exposure{}
			for _, e := range s.exposures {
				if e.RecordID != id {
					kept = append(kept, e)
				}
			}
			s.exposures = kept
			return s.saveLocked()
		}
	}
	return errNotFound
}

// Exposures returns the exposures for one record, newest first.
func (s *Store) Exposures(recordID string) []Exposure {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Exposure{}
	for _, e := range s.exposures {
		if e.RecordID == recordID {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	return out
}

// AllExposures returns every exposure, newest first.
func (s *Store) AllExposures() []Exposure {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]Exposure{}, s.exposures...)
	sort.Slice(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	return out
}

func (s *Store) AddExposure(recordID string, e Exposure) (Exposure, error) {
	if strings.TrimSpace(e.Description) == "" {
		return Exposure{}, errors.New("description is required")
	}
	if !validDate(e.Date) {
		return Exposure{}, errors.New("date must be a real date like 2024-09-15")
	}
	if e.Date == "" {
		e.Date = time.Now().Format("2006-01-02")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.findRecord(recordID) == nil {
		return Exposure{}, errNotFound
	}
	e.ID = itoa(s.nextExpID)
	s.nextExpID++
	e.RecordID = recordID
	s.exposures = append(s.exposures, e)
	return e, s.saveLocked()
}

// Report builds the summary: how many accounts, how many of each
// kind and risk level, and the most recent exposures.
func (s *Store) Report() Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	rep := Report{
		TotalRecords:   len(s.records),
		ByCategory:     map[string]int{},
		ByRisk:         map[string]int{},
		TotalExposures: len(s.exposures),
		RecentExposure: []Exposure{},
	}
	for _, r := range s.records {
		rep.ByCategory[r.Category]++
		rep.ByRisk[r.Risk]++
		if r.Risk == "high" {
			rep.HighRisk++
		}
	}
	recent := append([]Exposure{}, s.exposures...)
	sort.Slice(recent, func(i, j int) bool { return recent[i].Date > recent[j].Date })
	if len(recent) > 5 {
		recent = recent[:5]
	}
	rep.RecentExposure = recent
	return rep
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func ensureDir(path string) {
	dir := filepath.Dir(path)
	if dir != "." && dir != "" {
		_ = os.MkdirAll(dir, 0755)
	}
}
