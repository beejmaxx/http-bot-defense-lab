package console

import (
	"embed"
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/beejmaxx/http-bot-defense-lab/internal/behavior"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
)

//go:embed templates/*.html
var templateFiles embed.FS

type Account struct {
	ID                string
	Score             int
	ScoreSource       string
	Reasons           []string
	FirstSeen         time.Time
	LastSeen          time.Time
	RequestCount      int
	OrderCount        int
	ActiveDuration    time.Duration
	NetworkAccounts   int
	DeviceAccounts    int
	RecommendedAction string
	CurrentAction     string
	Events            []events.Request
}

type EnforcementAction struct {
	ID        int64
	AccountID string
	Action    string
	Note      string
	At        time.Time
}

type CaseStore struct {
	mu      sync.RWMutex
	nextID  int64
	actions []EnforcementAction
	latest  map[string]string
}

func NewCaseStore() *CaseStore {
	return &CaseStore{latest: make(map[string]string)}
}

func (s *CaseStore) Apply(accountID, action, note string, at time.Time) (EnforcementAction, error) {
	allowed := map[string]bool{
		"observe": true, "throttle": true, "challenge": true,
		"restrict": true, "close": true,
	}
	if accountID == "" || !allowed[action] {
		return EnforcementAction{}, fmt.Errorf("invalid account or action")
	}
	if strings.TrimSpace(note) == "" {
		return EnforcementAction{}, fmt.Errorf("an analyst note is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	record := EnforcementAction{
		ID:        s.nextID,
		AccountID: accountID,
		Action:    action,
		Note:      strings.TrimSpace(note),
		At:        at.UTC(),
	}
	s.actions = append(s.actions, record)
	s.latest[accountID] = action
	return record, nil
}

func (s *CaseStore) Latest(accountID string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.latest[accountID]
}

func (s *CaseStore) Actions() []EnforcementAction {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]EnforcementAction, len(s.actions))
	copy(result, s.actions)
	sort.Slice(result, func(i, j int) bool { return result[i].At.After(result[j].At) })
	return result
}

type Server struct {
	accounts  map[string]*Account
	ordered   []*Account
	cases     *CaseStore
	templates *template.Template
	handler   http.Handler
}

func New(requests []events.Request, assessments []behavior.Assessment, cases *CaseStore) (*Server, error) {
	if cases == nil {
		cases = NewCaseStore()
	}
	functions := template.FuncMap{
		"duration": func(value time.Duration) string {
			if value <= 0 {
				return "—"
			}
			return value.Round(time.Second).String()
		},
		"timestamp": func(value time.Time) string {
			if value.IsZero() {
				return "—"
			}
			return value.UTC().Format("2006-01-02 15:04:05 UTC")
		},
		"join": strings.Join,
		"riskClass": func(score int) string {
			switch {
			case score >= 80:
				return "critical"
			case score >= 60:
				return "high"
			case score >= 40:
				return "medium"
			default:
				return "low"
			}
		},
	}
	templates, err := template.New("").Funcs(functions).ParseFS(templateFiles, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse console templates: %w", err)
	}
	server := &Server{
		accounts:  buildAccounts(requests, assessments),
		cases:     cases,
		templates: templates,
	}
	for _, account := range server.accounts {
		server.ordered = append(server.ordered, account)
	}
	sort.Slice(server.ordered, func(i, j int) bool {
		if server.ordered[i].Score == server.ordered[j].Score {
			return server.ordered[i].ID < server.ordered[j].ID
		}
		return server.ordered[i].Score > server.ordered[j].Score
	})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.health)
	mux.HandleFunc("GET /", server.queue)
	mux.HandleFunc("GET /accounts/{accountID}", server.account)
	mux.HandleFunc("POST /accounts/{accountID}/actions", server.applyAction)
	mux.HandleFunc("GET /audit", server.audit)
	server.handler = securityHeaders(mux)
	return server, nil
}

func (s *Server) Handler() http.Handler { return s.handler }

func buildAccounts(requests []events.Request, assessments []behavior.Assessment) map[string]*Account {
	accounts := make(map[string]*Account)
	for _, assessment := range assessments {
		account := ensureAccount(accounts, assessment.AccountID)
		account.Score = assessment.Score
		account.ScoreSource = "asynchronous behavior"
		account.Reasons = append(account.Reasons, assessment.Reasons...)
		account.RequestCount = assessment.RequestCount
		account.OrderCount = assessment.OrderCount
		account.ActiveDuration = assessment.ActiveDuration
		account.NetworkAccounts = assessment.NetworkAccounts
		account.DeviceAccounts = assessment.DeviceAccounts
	}
	for _, event := range requests {
		account := ensureAccount(accounts, event.AccountID)
		account.Events = append(account.Events, event)
		if account.FirstSeen.IsZero() || event.At.Before(account.FirstSeen) {
			account.FirstSeen = event.At
		}
		if account.LastSeen.IsZero() || event.At.After(account.LastSeen) {
			account.LastSeen = event.At
		}
		if event.Decision.Score > account.Score {
			account.Score = event.Decision.Score
			account.ScoreSource = "request-time policy"
		}
		account.Reasons = append(account.Reasons, event.Decision.Reasons...)
	}
	for _, account := range accounts {
		account.Reasons = uniqueSorted(account.Reasons)
		account.RecommendedAction = recommendation(account.Score)
		sort.Slice(account.Events, func(i, j int) bool { return account.Events[i].At.After(account.Events[j].At) })
	}
	return accounts
}

func ensureAccount(accounts map[string]*Account, accountID string) *Account {
	account := accounts[accountID]
	if account == nil {
		account = &Account{ID: accountID}
		accounts[accountID] = account
	}
	return account
}

func uniqueSorted(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value != "" {
			seen[value] = struct{}{}
		}
	}
	result := make([]string, 0, len(seen))
	for value := range seen {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func recommendation(score int) string {
	switch {
	case score >= 80:
		return "challenge"
	case score >= 60:
		return "review"
	case score >= 40:
		return "observe"
	default:
		return "none"
	}
}

type queueData struct {
	Accounts      []*Account
	TotalAccounts int
	QueueCount    int
	HighRiskCount int
	RequestCount  int
}

func (s *Server) queue(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data := queueData{TotalAccounts: len(s.ordered)}
	for _, account := range s.ordered {
		data.RequestCount += len(account.Events)
		if account.Score >= 40 {
			copy := *account
			copy.CurrentAction = s.cases.Latest(account.ID)
			data.Accounts = append(data.Accounts, &copy)
			data.QueueCount++
		}
		if account.Score >= 60 {
			data.HighRiskCount++
		}
	}
	s.render(w, "queue.html", data)
}

func (s *Server) account(w http.ResponseWriter, r *http.Request) {
	account := s.accounts[r.PathValue("accountID")]
	if account == nil {
		http.NotFound(w, r)
		return
	}
	copy := *account
	copy.CurrentAction = s.cases.Latest(account.ID)
	if len(copy.Events) > 100 {
		copy.Events = copy.Events[:100]
	}
	s.render(w, "account.html", copy)
}

func (s *Server) applyAction(w http.ResponseWriter, r *http.Request) {
	accountID := r.PathValue("accountID")
	if s.accounts[accountID] == nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if _, err := s.cases.Apply(accountID, r.Form.Get("action"), r.Form.Get("note"), time.Now()); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/accounts/"+accountID, http.StatusSeeOther)
}

func (s *Server) audit(w http.ResponseWriter, _ *http.Request) {
	s.render(w, "audit.html", s.cases.Actions())
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func (s *Server) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.templates.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "render template", http.StatusInternalServerError)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}
