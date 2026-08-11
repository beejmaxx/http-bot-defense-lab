package simulator

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"sort"
	"time"

	clockpkg "github.com/beejmaxx/http-bot-defense-lab/internal/clock"
	"github.com/beejmaxx/http-bot-defense-lab/internal/events"
)

type Identity struct {
	AccountID string
	SessionID string
	DeviceID  string
	NetworkID string
}

type ScheduledRequest struct {
	At       time.Time
	Identity Identity
	Method   string
	Path     string
	Body     []byte
}

type Scenario struct {
	Name     string
	Seed     int64
	Start    time.Time
	Requests []ScheduledRequest
	Truth    []events.Truth
}

type DemoOptions struct {
	CasualAccounts       int
	PowerAccounts        int
	FixedBotAccounts     int
	HumanizedBotAccounts int
	CoordinatedClusters  int
	AccountsPerCluster   int
}

func DefaultDemoOptions() DemoOptions {
	return DemoOptions{
		CasualAccounts:       30,
		PowerAccounts:        20,
		FixedBotAccounts:     10,
		HumanizedBotAccounts: 5,
		CoordinatedClusters:  3,
		AccountsPerCluster:   3,
	}
}

// DemoScenario returns a population containing multiple instances of three
// behavioral profiles. Randomness affects legitimate timing and item choice,
// but the supplied seed makes the full schedule reproducible.
func DemoScenario(seed int64, options DemoOptions) Scenario {
	start := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	rng := rand.New(rand.NewSource(seed))
	scenario := Scenario{Name: "vertical-slice", Seed: seed, Start: start}
	nextIdentity := 0

	for i := range options.CasualAccounts {
		identity := identityFor(nextIdentity)
		nextIdentity++
		// Three legitimate household accounts share a network but do not act in
		// concert. They also share a device, a weak signal that must not be enough
		// to cross the intervention threshold by itself.
		if i < 3 {
			identity.NetworkID = "network-pool-000"
			identity.DeviceID = "device-pool-000"
		}
		scenario.Truth = append(scenario.Truth, events.Truth{
			AccountID: identity.AccountID,
			Class:     "legitimate",
			Profile:   "casual-human",
		})
		scenario.Requests = append(scenario.Requests, casualProfile(rng, start, identity)...)
	}
	for range options.PowerAccounts {
		identity := identityFor(nextIdentity)
		nextIdentity++
		scenario.Truth = append(scenario.Truth, events.Truth{
			AccountID: identity.AccountID,
			Class:     "legitimate",
			Profile:   "power-human",
		})
		scenario.Requests = append(scenario.Requests, powerProfile(rng, start, identity)...)
	}
	for range options.FixedBotAccounts {
		identity := identityFor(nextIdentity)
		nextIdentity++
		scenario.Truth = append(scenario.Truth, events.Truth{
			AccountID: identity.AccountID,
			Class:     "bot",
			Profile:   "fixed-loop-bot",
		})
		scenario.Requests = append(scenario.Requests, fixedBotProfile(rng, start, identity)...)
	}
	for range options.HumanizedBotAccounts {
		identity := identityFor(nextIdentity)
		nextIdentity++
		scenario.Truth = append(scenario.Truth, events.Truth{
			AccountID: identity.AccountID,
			Class:     "bot",
			Profile:   "humanized-bot",
		})
		scenario.Requests = append(scenario.Requests, humanizedBotProfile(rng, start, identity)...)
	}
	for cluster := range options.CoordinatedClusters {
		identities := make([]Identity, 0, options.AccountsPerCluster)
		for range options.AccountsPerCluster {
			identity := identityFor(nextIdentity)
			nextIdentity++
			identity.NetworkID = fmt.Sprintf("network-pool-%03d", cluster+1)
			identities = append(identities, identity)
			scenario.Truth = append(scenario.Truth, events.Truth{
				AccountID: identity.AccountID,
				Class:     "bot",
				Profile:   "coordinated-bot",
			})
		}
		scenario.Requests = append(scenario.Requests, coordinatedBotProfile(rng, start, identities)...)
	}

	sort.SliceStable(scenario.Requests, func(i, j int) bool {
		if scenario.Requests[i].At.Equal(scenario.Requests[j].At) {
			return scenario.Requests[i].Identity.AccountID < scenario.Requests[j].Identity.AccountID
		}
		return scenario.Requests[i].At.Before(scenario.Requests[j].At)
	})
	sort.Slice(scenario.Truth, func(i, j int) bool { return scenario.Truth[i].AccountID < scenario.Truth[j].AccountID })
	return scenario
}

func identityFor(index int) Identity {
	suffix := fmt.Sprintf("%04d", index)
	return Identity{
		AccountID: "account-" + suffix,
		SessionID: "session-" + suffix,
		DeviceID:  "device-" + suffix,
		NetworkID: "network-" + suffix,
	}
}

func casualProfile(rng *rand.Rand, start time.Time, identity Identity) []ScheduledRequest {
	requests := make([]ScheduledRequest, 0, 14)
	offset := time.Duration(rng.Intn(30)) * time.Second
	for i := range 14 {
		method, path, body := http.MethodGet, "/v1/market/items", []byte(nil)
		switch i {
		case 0, 5, 10:
			path = "/v1/account"
		case 7, 12:
			method, path, body = orderRequest(rng, i)
		}
		requests = append(requests, ScheduledRequest{
			At:       start.Add(offset),
			Identity: identity,
			Method:   method,
			Path:     path,
			Body:     body,
		})
		offset += time.Duration(18+rng.Intn(73)) * time.Second
	}
	return requests
}

func powerProfile(rng *rand.Rand, start time.Time, identity Identity) []ScheduledRequest {
	requests := make([]ScheduledRequest, 0, 50)
	offset := time.Duration(rng.Intn(20)) * time.Second
	for i := range 50 {
		method, path, body := http.MethodGet, "/v1/market/items", []byte(nil)
		switch {
		case i%7 == 3:
			method, path, body = orderRequest(rng, i)
		case i%5 == 2:
			path = "/v1/orders"
		case i%11 == 0:
			path = "/v1/account"
		}
		requests = append(requests, ScheduledRequest{
			At:       start.Add(offset),
			Identity: identity,
			Method:   method,
			Path:     path,
			Body:     body,
		})
		// Deliberately irregular and occasionally quick, but not sustained at
		// machine rate. This profile protects expert users from naive rules.
		offset += time.Duration(2_000+rng.Intn(12_000)) * time.Millisecond
	}
	return requests
}

func fixedBotProfile(rng *rand.Rand, start time.Time, identity Identity) []ScheduledRequest {
	requests := make([]ScheduledRequest, 0, 50)
	offset := time.Duration(rng.Intn(45)) * time.Second
	for i := range 50 {
		method, path, body := orderRequest(rng, i)
		requests = append(requests, ScheduledRequest{
			At:       start.Add(offset),
			Identity: identity,
			Method:   method,
			Path:     path,
			Body:     body,
		})
		offset += 500 * time.Millisecond
	}
	return requests
}

func humanizedBotProfile(rng *rand.Rand, start time.Time, identity Identity) []ScheduledRequest {
	requests := make([]ScheduledRequest, 0, 80)
	offset := time.Duration(rng.Intn(30)) * time.Second
	for i := range 80 {
		method, path, body := orderRequest(rng, i)
		if i%10 == 4 || i%10 == 8 {
			method, path, body = http.MethodGet, "/v1/orders", nil
		}
		requests = append(requests, ScheduledRequest{
			At:       start.Add(offset),
			Identity: identity,
			Method:   method,
			Path:     path,
			Body:     body,
		})
		// Wide jitter defeats the simple periodicity rule, and the interval is
		// too slow for the request-rate rule.
		offset += time.Duration(15_000+rng.Intn(35_000)) * time.Millisecond
	}
	return requests
}

func coordinatedBotProfile(rng *rand.Rand, start time.Time, identities []Identity) []ScheduledRequest {
	if len(identities) == 0 {
		return nil
	}
	requests := make([]ScheduledRequest, 0, len(identities)*40)
	offset := time.Duration(rng.Intn(30)) * time.Second
	for sequence := range 40 {
		for accountIndex, identity := range identities {
			method, path, body := orderRequest(rng, sequence)
			requests = append(requests, ScheduledRequest{
				At:       start.Add(offset).Add(time.Duration(accountIndex) * 50 * time.Millisecond),
				Identity: identity,
				Method:   method,
				Path:     path,
				Body:     body,
			})
		}
		// Each account remains below online velocity thresholds; correlation
		// across the shared network exposes the coordinated schedule.
		offset += time.Duration(20_000+rng.Intn(15_000)) * time.Millisecond
	}
	return requests
}

func orderRequest(rng *rand.Rand, sequence int) (string, string, []byte) {
	items := []string{"item-curveball", "item-diamond", "item-stadium", "item-sponsor"}
	item := items[rng.Intn(len(items))]
	price := 100 + (sequence % 20)
	body := []byte(fmt.Sprintf(`{"item_id":%q,"side":"buy","price":%d,"quantity":1}`, item, price))
	return http.MethodPost, "/v1/orders", body
}

type Result struct {
	At        time.Time
	AccountID string
	Status    int
	Action    string
	RequestID string
}

type Runner struct {
	BaseURL string
	Client  *http.Client
	Clock   *clockpkg.Manual
}

func (r Runner) Run(ctx context.Context, scenario Scenario) ([]Result, error) {
	if r.BaseURL == "" || r.Clock == nil {
		return nil, fmt.Errorf("runner requires base URL and manual clock")
	}
	client := r.Client
	if client == nil {
		client = http.DefaultClient
	}
	results := make([]Result, 0, len(scenario.Requests))
	for _, scheduled := range scenario.Requests {
		r.Clock.Set(scheduled.At)
		request, err := http.NewRequestWithContext(
			ctx,
			scheduled.Method,
			r.BaseURL+scheduled.Path,
			bytes.NewReader(scheduled.Body),
		)
		if err != nil {
			return nil, fmt.Errorf("create simulated request: %w", err)
		}
		request.Header.Set("X-Account-ID", scheduled.Identity.AccountID)
		request.Header.Set("X-Session-ID", scheduled.Identity.SessionID)
		request.Header.Set("X-Device-ID", scheduled.Identity.DeviceID)
		request.Header.Set("X-Network-ID", scheduled.Identity.NetworkID)
		if scheduled.Body != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		response, err := client.Do(request)
		if err != nil {
			return nil, fmt.Errorf("execute simulated request: %w", err)
		}
		_, copyErr := io.Copy(io.Discard, response.Body)
		closeErr := response.Body.Close()
		if copyErr != nil {
			return nil, fmt.Errorf("read simulated response: %w", copyErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("close simulated response: %w", closeErr)
		}
		results = append(results, Result{
			At:        scheduled.At,
			AccountID: scheduled.Identity.AccountID,
			Status:    response.StatusCode,
			Action:    response.Header.Get("X-Policy-Action"),
			RequestID: response.Header.Get("X-Request-ID"),
		})
	}
	return results, nil
}
