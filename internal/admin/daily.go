package admin

import (
	"encoding/json"
	"log"
	"os"
	"sync"
	"time"
)

// DailyStats persists per-day counters across restarts
type DailyStats struct {
	Date     string `json:"date"`
	Total    int64  `json:"total"`
	BidYes   int64  `json:"bid_yes"`
	BidNo    int64  `json:"bid_no"`
	Errors   int64  `json:"errors"`
	Timeouts int64  `json:"timeouts"`
}

var (
	dailyMu    sync.Mutex
	dailyFile  = "/opt/rta-gateway/daily_stats.json"
	cumulFile  = "/opt/rta-gateway/cumul_stats.json"
	todayStats DailyStats
	cumulStats DailyStats // 跨重启累积，不清零
)

func initDaily() {
	dailyMu.Lock()
	defer dailyMu.Unlock()

	today := time.Now().Format("2006-01-02")

	// Load cumulative (never resets)
	data, err := os.ReadFile(cumulFile)
	if err == nil {
		var cs DailyStats
		if json.Unmarshal(data, &cs) == nil {
			cumulStats = cs
			log.Printf("cumul: loaded %d req", cs.Total)
		}
	}

	// Load today
	data, err = os.ReadFile(dailyFile)
	if err == nil {
		var ds DailyStats
		if json.Unmarshal(data, &ds) == nil && ds.Date == today {
			todayStats = ds
			log.Printf("daily: loaded %s (%d req)", today, ds.Total)
			return
		}
	}
	todayStats = DailyStats{Date: today}
	saveDailyLocked()
	log.Printf("daily: new day %s", today)
}

func saveDailyLocked() {
	data, _ := json.Marshal(todayStats)
	os.WriteFile(dailyFile, data, 0644)
}

func RecordDaily(total, bidYes, bidNo, errors, timeouts int64) {
	dailyMu.Lock()
	defer dailyMu.Unlock()

	now := time.Now().Format("2006-01-02")
	if todayStats.Date != now {
		initDaily()
	}
	// Aggregate: add per-request deltas
}

// RecordDailyDelta records one more request (called alongside Record)
func RecordDailyDelta(bid bool, isErr bool, isTimeout bool) {
	dailyMu.Lock()
	defer dailyMu.Unlock()

	now := time.Now().Format("2006-01-02")
	if todayStats.Date != now {
		// New day: auto-save old, start fresh
		todayStats = DailyStats{Date: now}
	}

	todayStats.Total++
	if isErr {
		todayStats.Errors++
		if isTimeout {
			todayStats.Timeouts++
		}
	} else if bid {
		todayStats.BidYes++
	} else {
		todayStats.BidNo++
	}

	// Also update cumulative (never resets)
	cumulStats.Total++
	if isErr {
		cumulStats.Errors++
		if isTimeout {
			cumulStats.Timeouts++
		}
	} else if bid {
		cumulStats.BidYes++
	} else {
		cumulStats.BidNo++
	}

	// Save every 10 records
	if todayStats.Total%10 == 0 {
		saveDailyLocked()
		saveCumulLocked()
	}
}

func GetDailyStats() map[string]interface{} {
	dailyMu.Lock()
	defer dailyMu.Unlock()

	now := time.Now().Format("2006-01-02")
	if todayStats.Date != now {
		// Day changed, handled by RecordDailyDelta
	}

	total := todayStats.Total
	if total == 0 {
		total = 1
	}
	validTotal := todayStats.Total - todayStats.Timeouts
	if validTotal < 1 {
		validTotal = 1
	}

	return map[string]interface{}{
		"date":         todayStats.Date,
		"total":        todayStats.Total,
		"bid_yes":      todayStats.BidYes,
		"bid_no":       todayStats.BidNo,
		"errors":       todayStats.Errors,
		"timeouts":     todayStats.Timeouts,
		"timeout_rate": float64(todayStats.Timeouts) / float64(total) * 100,
		"bid_rate":     float64(todayStats.BidYes) / float64(validTotal) * 100,
	}
}

func GetCumulStats() map[string]interface{} {
	dailyMu.Lock()
	defer dailyMu.Unlock()

	total := cumulStats.Total
	if total == 0 {
		total = 1
	}
	validTotal := cumulStats.Total - cumulStats.Timeouts
	if validTotal < 1 {
		validTotal = 1
	}

	return map[string]interface{}{
		"total":        cumulStats.Total,
		"bid_yes":      cumulStats.BidYes,
		"bid_no":       cumulStats.BidNo,
		"errors":       cumulStats.Errors,
		"timeouts":     cumulStats.Timeouts,
		"timeout_rate": float64(cumulStats.Timeouts) / float64(total) * 100,
		"bid_rate":     float64(cumulStats.BidYes) / float64(validTotal) * 100,
	}
}

// ForceSaveDaily flushes daily stats to disk
func ForceSaveDaily() {
	dailyMu.Lock()
	defer dailyMu.Unlock()
	saveDailyLocked()
	saveCumulLocked()
}

func saveCumulLocked() {
	data, _ := json.Marshal(cumulStats)
	os.WriteFile(cumulFile, data, 0644)
}
