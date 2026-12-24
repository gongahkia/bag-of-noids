package usage

import (
	"sort"
	"time"
)

type DayUsage struct {
	Day      string `json:"day"`
	Requests int    `json:"requests"`
	Tokens   int64  `json:"tokens"`
}
type ProviderUsage struct {
	Name              string `json:"name"`
	Requests          int    `json:"requests"`
	Tokens            int64  `json:"tokens"`
	EstimatedRequests int    `json:"estimated_requests"`
}

// Dashboard reads display aggregates under one ledger lock; admission stays lightweight.
func (s Store) Dashboard(now time.Time) (Snapshot, error) {
	unlock, err := s.lock()
	if err != nil {
		return Snapshot{}, err
	}
	defer unlock()
	result, err := s.snapshot(now)
	if err != nil {
		return result, err
	}
	for offset := -6; offset <= 0; offset++ {
		date := now.UTC().AddDate(0, 0, offset).Format("2006-01-02")
		day, err := s.day(date)
		if err != nil {
			return Snapshot{}, err
		}
		total := totals(day)
		result.History = append(result.History, DayUsage{Day: date, Requests: total.Requests, Tokens: total.Tokens})
		if offset != 0 {
			continue
		}
		providers := map[string]ProviderUsage{}
		for _, charge := range day.Charges {
			name := charge.Provider
			if name == "" {
				name = "Unspecified provider"
			}
			value := providers[name]
			value.Name = name
			value.Requests++
			value.Tokens += charge.Tokens
			if charge.Estimated {
				value.EstimatedRequests++
			}
			providers[name] = value
		}
		for _, provider := range providers {
			result.Providers = append(result.Providers, provider)
		}
		sort.Slice(result.Providers, func(i, j int) bool {
			a, b := result.Providers[i], result.Providers[j]
			if a.Requests != b.Requests {
				return a.Requests > b.Requests
			}
			return a.Name < b.Name
		})
	}
	return result, nil
}

// PeriodDay is one day on this computer's clock, split by hour, provider and
// kind of work, so any period can be added up for display.
type PeriodDay struct {
	Day          string          `json:"day"`
	Requests     int             `json:"requests"`
	Tokens       int64           `json:"tokens"`
	Failed       int             `json:"failed"`
	HourRequests []int           `json:"hour_requests"`
	HourTokens   []int64         `json:"hour_tokens"`
	Providers    []ProviderUsage `json:"providers"`
	Categories   map[string]int  `json:"categories"`
}

// Days lists the days with requests among the last `count`, oldest first.
// The ledger keeps UTC days, so each request is placed by when it started.
func (s Store) Days(now time.Time, count int) ([]PeriodDay, error) {
	first := time.Date(now.Year(), now.Month(), now.Day()-count+1, 0, 0, 0, 0, now.Location())
	days := map[string]*PeriodDay{}
	providers := map[string]map[string]ProviderUsage{}
	for at := first.UTC(); !at.After(now.UTC().AddDate(0, 0, 1)); at = at.AddDate(0, 0, 1) {
		ledger, err := s.day(at.Format("2006-01-02"))
		if err != nil {
			return nil, err
		}
		for _, charge := range ledger.Charges {
			started := charge.StartedAt.In(now.Location())
			if started.Before(first) || started.After(now) {
				continue
			}
			date := started.Format("2006-01-02")
			day := days[date]
			if day == nil {
				day = &PeriodDay{Day: date, HourRequests: make([]int, 24), HourTokens: make([]int64, 24), Categories: map[string]int{}}
				days[date], providers[date] = day, map[string]ProviderUsage{}
			}
			day.Requests++
			day.Tokens += charge.Tokens
			if charge.Failed {
				day.Failed++
			}
			day.HourRequests[started.Hour()]++
			day.HourTokens[started.Hour()] += charge.Tokens
			day.Categories[charge.Category]++
			value := providers[date][charge.Provider]
			value.Name = charge.Provider
			value.Requests++
			value.Tokens += charge.Tokens
			providers[date][charge.Provider] = value
		}
	}
	result := []PeriodDay{}
	for date, day := range days {
		for _, provider := range providers[date] {
			day.Providers = append(day.Providers, provider)
		}
		sort.Slice(day.Providers, func(i, j int) bool { return day.Providers[i].Name < day.Providers[j].Name })
		result = append(result, *day)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Day < result[j].Day })
	return result, nil
}
