package operations

import (
	"embed"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

//go:embed templates/dashboard.html
var dashboardFiles embed.FS

type Dashboard struct {
	template *template.Template
}

type DashboardData struct {
	Inputs       Inputs
	Outputs      Outputs
	Sensitivity  []SensitivityPoint
	Presets      []PresetLink
	ActivePreset string
}

type PresetLink struct {
	Name        string
	Description string
	URL         string
}

func NewDashboard() (*Dashboard, error) {
	functions := template.FuncMap{
		"number":  formatNumber,
		"decimal": func(value float64) string { return strconv.FormatFloat(value, 'f', 1, 64) },
		"percent": func(value float64) string { return fmt.Sprintf("%.1f%%", value*100) },
		"ratePercent": func(value float64) string {
			percentage := value * 100
			if percentage < .1 {
				return fmt.Sprintf("%.3f%%", percentage)
			}
			if percentage < 1 {
				return fmt.Sprintf("%.2f%%", percentage)
			}
			return fmt.Sprintf("%.1f%%", percentage)
		},
		"rateInput": func(value float64) string { return strconv.FormatFloat(value*100, 'f', -1, 64) },
		"input":     func(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) },
		"money":     formatMoney,
		"signedMoney": func(value float64) string {
			if value >= 0 {
				return "+" + formatMoney(value)
			}
			return "−" + formatMoney(-value)
		},
		"signedNumber": func(value float64) string {
			if value > .000001 {
				return "+" + formatNumber(value)
			}
			if value < -.000001 {
				return "−" + formatNumber(-value)
			}
			return "0"
		},
		"bar": func(value, maximum float64) string {
			if maximum <= 0 {
				return "0"
			}
			width := value / maximum * 100
			if width < 0 {
				width = 0
			}
			if width > 100 {
				width = 100
			}
			return strconv.FormatFloat(width, 'f', 1, 64)
		},
		"capacityClass": func(value float64) string {
			if value <= .9 {
				return "good"
			}
			if value <= 1 {
				return "warn"
			}
			return "bad"
		},
		"frictionClass": func(value float64) string {
			if value <= 10 {
				return "good"
			}
			if value <= 40 {
				return "warn"
			}
			return "bad"
		},
		"outcomeClass": func(value float64) string {
			if value >= .6 {
				return "good"
			}
			if value >= .4 {
				return "warn"
			}
			return "bad"
		},
		"valueClass": func(value float64) string {
			if value >= 0 {
				return "good"
			}
			return "bad"
		},
	}
	parsed, err := template.New("dashboard.html").Funcs(functions).ParseFS(dashboardFiles, "templates/dashboard.html")
	if err != nil {
		return nil, err
	}
	return &Dashboard{template: parsed}, nil
}

func (d *Dashboard) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("GET /", d.serve)
	return mux
}

func (d *Dashboard) serve(w http.ResponseWriter, request *http.Request) {
	input, active := inputsFromQuery(request.URL.Query())
	links := make([]PresetLink, 0, len(Presets()))
	for _, preset := range Presets() {
		links = append(links, PresetLink{Name: preset.Name, Description: preset.Description, URL: "/?preset=" + url.QueryEscape(preset.Name)})
	}
	data := DashboardData{Inputs: input, Outputs: Calculate(input), Sensitivity: Sensitivity(input), Presets: links, ActivePreset: active}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := d.template.ExecuteTemplate(w, "dashboard.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func inputsFromQuery(values url.Values) (Inputs, string) {
	input := DefaultInputs()
	active := values.Get("preset")
	if active != "" {
		for _, preset := range Presets() {
			if preset.Name == active {
				return preset.Inputs, active
			}
		}
	}
	if len(values) == 0 {
		return input, "balanced"
	}
	parse := func(key string, destination *float64) {
		if raw := strings.TrimSpace(values.Get(key)); raw != "" {
			if parsed, err := strconv.ParseFloat(raw, 64); err == nil {
				*destination = parsed
			}
		}
	}
	parseRate := func(key string, destination *float64) {
		if raw := strings.TrimSpace(values.Get(key)); raw != "" {
			if parsed, err := strconv.ParseFloat(raw, 64); err == nil {
				*destination = parsed / 100
			}
		}
	}
	parse("daily_accounts", &input.DailyAccounts)
	parseRate("bot_prevalence", &input.BotPrevalence)
	parseRate("detector_recall", &input.DetectorRecall)
	parseRate("false_positive_rate", &input.FalsePositiveRate)
	parseRate("intervention_coverage", &input.InterventionCoverage)
	parseRate("bot_stop_rate", &input.BotStopRate)
	parseRate("legit_completion", &input.LegitChallengeCompletion)
	parseRate("review_referral", &input.ReviewReferralRate)
	parse("analyst_capacity", &input.AnalystCapacity)
	parse("minutes_per_case", &input.MinutesPerCase)
	parse("starting_backlog", &input.StartingBacklog)
	parseRate("appeal_rate", &input.AppealRate)
	parseRate("appeal_overturn", &input.AppealOverturnRate)
	parse("harm_per_bot", &input.HarmPerBotAccount)
	parse("false_positive_cost", &input.FalsePositiveUnitCost)
	parse("analyst_hourly_cost", &input.AnalystHourlyCost)
	return Normalize(input), "custom"
}

func formatNumber(value float64) string {
	rounded := fmt.Sprintf("%.0f", value)
	start := 0
	if strings.HasPrefix(rounded, "-") {
		start = 1
	}
	for index := len(rounded) - 3; index > start; index -= 3 {
		rounded = rounded[:index] + "," + rounded[index:]
	}
	return rounded
}

func formatMoney(value float64) string {
	if value >= 1_000_000 {
		return fmt.Sprintf("$%.2fM", value/1_000_000)
	}
	if value >= 1_000 {
		return fmt.Sprintf("$%.1fK", value/1_000)
	}
	return fmt.Sprintf("$%.0f", value)
}
