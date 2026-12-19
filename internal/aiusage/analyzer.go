package aiusage

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"dev-dashboard/internal/config"
	"dev-dashboard/internal/types"
)

var aiProjectColors = []string{
	"#0ea5e9", "#10b981", "#8b5cf6", "#f59e0b", "#ec4899",
	"#14b8a6", "#6366f1", "#f97316", "#06b6d4", "#84cc16",
}

// ReportOptions controls time window, source filter, and user quota budgets.
type ReportOptions struct {
	Days            int     // 0 = all time, 7, 30, 90
	SourceFilter    string  // "all" | "antigravity" | "gemini-cli"
	PlanPreset      string  // "pro" | "ultra" | "custom"
	Budget5hUSD     float64 // API-equivalent USD budget for 5h rolling window
	BudgetWeeklyUSD float64 // API-equivalent USD budget for weekly cap
	SourcesSummary  string
	Now             time.Time
}

// BuildReport produces complete token analytics, 5h/weekly quota windows, drivers, and optimization recommendations.
func BuildReport(allEvents []TurnEvent, opts ReportOptions) types.AIUsageReport {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	if opts.Budget5hUSD <= 0 {
		opts.Budget5hUSD = 15.0
	}
	if opts.BudgetWeeklyUSD <= 0 {
		opts.BudgetWeeklyUSD = 60.0
	}
	if opts.SourceFilter == "" {
		opts.SourceFilter = "all"
	}
	if opts.PlanPreset == "" {
		opts.PlanPreset = "pro"
	}

	// Filter by source first (live 5h & current week always reflect source filter, regardless of Days range!)
	sourceFiltered := make([]TurnEvent, 0, len(allEvents))
	for _, ev := range allEvents {
		if opts.SourceFilter != "all" && ev.Source != opts.SourceFilter {
			continue
		}
		sourceFiltered = append(sourceFiltered, ev)
	}

	// Current live rolling 5-hour window & rolling 7-day week
	current5h := buildRolling5hWindow(sourceFiltered, now, opts.Budget5hUSD)
	currentWeek := buildRollingWeekWindow(sourceFiltered, now, opts.BudgetWeeklyUSD)

	// Filter events to requested time range
	var cutoff time.Time
	if opts.Days > 0 {
		cutoff = now.AddDate(0, 0, -opts.Days)
	}
	rangeEvents := make([]TurnEvent, 0, len(sourceFiltered))
	for _, ev := range sourceFiltered {
		if !cutoff.IsZero() && ev.Timestamp.Before(cutoff) {
			continue
		}
		rangeEvents = append(rangeEvents, ev)
	}

	// Aggregate totals, projects, models, daily, conversations
	var totalIn, totalCache, totalOut int64
	var totalCost float64
	convSeen := map[string]bool{}

	type projAcc struct {
		name        string
		path        string
		mapped      bool
		convs       map[string]bool
		turns       int
		inTok       int64
		cacheTok    int64
		outTok      int64
		cost        float64
		modelCost   map[string]float64
		lastActive  time.Time
	}
	projMap := map[string]*projAcc{}

	type modelAcc struct {
		id       string
		source   string
		turns    int
		inTok    int64
		cacheTok int64
		outTok   int64
		thTok    int64
		cost     float64
	}
	modelMap := map[string]*modelAcc{}

	type convAcc struct {
		id          string
		title       string
		projName    string
		projPath    string
		source      string
		isSubagent  bool
		turns       int
		inTok       int64
		cacheTok    int64
		outTok      int64
		cost        float64
		modelCost   map[string]float64
		lastActive  time.Time
	}
	convMap := map[string]*convAcc{}

	dailyMap := map[string]*types.AIDailyUsage{}

	for _, ev := range rangeEvents {
		cost := EstimateCostUSD(ev.ModelID, ev.InputTokens, ev.CacheReadTokens, ev.OutputTokens)
		totalIn += ev.InputTokens
		totalCache += ev.CacheReadTokens
		totalOut += ev.OutputTokens
		totalCost += cost
		convSeen[ev.ConversationID] = true

		// Project
		pKey := strings.ToLower(ev.ProjectPath)
		if pKey == "" {
			pKey = "name:" + strings.ToLower(ev.ProjectName)
		}
		pa := projMap[pKey]
		if pa == nil {
			pa = &projAcc{
				name:      ev.ProjectName,
				path:      ev.ProjectPath,
				mapped:    ev.MappedToLocal,
				convs:     map[string]bool{},
				modelCost: map[string]float64{},
			}
			projMap[pKey] = pa
		}
		pa.convs[ev.ConversationID] = true
		pa.turns++
		pa.inTok += ev.InputTokens
		pa.cacheTok += ev.CacheReadTokens
		pa.outTok += ev.OutputTokens
		pa.cost += cost
		pa.modelCost[ev.ModelID] += cost
		if ev.Timestamp.After(pa.lastActive) {
			pa.lastActive = ev.Timestamp
		}

		// Model
		mID := ev.ModelID
		if mID == "" {
			mID = "unknown"
		}
		mKey := ev.Source + "|" + mID
		ma := modelMap[mKey]
		if ma == nil {
			ma = &modelAcc{id: mID, source: ev.Source}
			modelMap[mKey] = ma
		}
		ma.turns++
		ma.inTok += ev.InputTokens
		ma.cacheTok += ev.CacheReadTokens
		ma.outTok += ev.OutputTokens
		ma.thTok += ev.ThoughtTokens
		ma.cost += cost

		// Conversation
		ca := convMap[ev.ConversationID]
		if ca == nil {
			ca = &convAcc{
				id:         ev.ConversationID,
				title:      ev.Title,
				projName:   ev.ProjectName,
				projPath:   ev.ProjectPath,
				source:     ev.Source,
				isSubagent: ev.IsSubagent,
				modelCost:  map[string]float64{},
			}
			convMap[ev.ConversationID] = ca
		}
		ca.turns++
		ca.inTok += ev.InputTokens
		ca.cacheTok += ev.CacheReadTokens
		ca.outTok += ev.OutputTokens
		ca.cost += cost
		ca.modelCost[ev.ModelID] += cost
		if ev.Timestamp.After(ca.lastActive) {
			ca.lastActive = ev.Timestamp
		}

		// Daily
		dKey := ev.Timestamp.In(now.Location()).Format("2006-01-02")
		du := dailyMap[dKey]
		if du == nil {
			du = &types.AIDailyUsage{Date: dKey}
			dailyMap[dKey] = du
		}
		du.Turns++
		du.InputTokens += ev.InputTokens
		du.CacheReadTokens += ev.CacheReadTokens
		du.OutputTokens += ev.OutputTokens
		du.EstCostUSD += cost
	}

	// Build Projects slice
	projects := make([]types.AIProjectUsage, 0, len(projMap))
	for _, pa := range projMap {
		topModel := topKeyByCost(pa.modelCost)
		projects = append(projects, types.AIProjectUsage{
			ProjectName:     pa.name,
			ProjectPath:     pa.path,
			Conversations:   len(pa.convs),
			Turns:           pa.turns,
			InputTokens:     pa.inTok,
			CacheReadTokens: pa.cacheTok,
			OutputTokens:    pa.outTok,
			EstCostUSD:      round2(pa.cost),
			SharePercent:    pctOf(pa.cost, totalCost),
			CacheHitPercent: cacheHitPct(pa.inTok, pa.cacheTok),
			TopModel:        ParseModel(topModel).Label,
			LastActive:      pa.lastActive.Format(time.RFC3339),
			MappedToLocal:   pa.mapped,
		})
	}
	sort.Slice(projects, func(i, j int) bool {
		return projects[i].EstCostUSD > projects[j].EstCostUSD
	})
	for i := range projects {
		projects[i].Color = aiProjectColors[i%len(aiProjectColors)]
	}

	// Build Models slice
	models := make([]types.AIModelBreakdown, 0, len(modelMap))
	for _, ma := range modelMap {
		r := ParseModel(ma.id)
		avgOut := 0.0
		if ma.turns > 0 {
			avgOut = float64(ma.outTok) / float64(ma.turns)
		}
		models = append(models, types.AIModelBreakdown{
			ModelID:          ma.id,
			Label:            r.Label,
			Family:           r.Family,
			Effort:           r.Effort,
			Source:           ma.source,
			Turns:            ma.turns,
			InputTokens:      ma.inTok,
			CacheReadTokens:  ma.cacheTok,
			OutputTokens:     ma.outTok,
			ThoughtTokens:    ma.thTok,
			EstCostUSD:       round2(ma.cost),
			SharePercent:     pctOf(ma.cost, totalCost),
			AvgOutputPerTurn: math.Round(avgOut),
			InputRatePerM:    r.InputRatePerM,
			CacheRatePerM:    r.CacheRatePerM,
			OutputRatePerM:   r.OutputRatePerM,
		})
	}
	sort.Slice(models, func(i, j int) bool {
		return models[i].EstCostUSD > models[j].EstCostUSD
	})

	// Build Daily slice sorted ascending
	daily := make([]types.AIDailyUsage, 0, len(dailyMap))
	for _, d := range dailyMap {
		d.EstCostUSD = round2(d.EstCostUSD)
		daily = append(daily, *d)
	}
	sort.Slice(daily, func(i, j int) bool {
		return daily[i].Date < daily[j].Date
	})

	// Build Top Conversations slice
	convs := make([]types.AIConversationSummary, 0, len(convMap))
	for _, ca := range convMap {
		topM := topKeyByCost(ca.modelCost)
		convs = append(convs, types.AIConversationSummary{
			ConversationID:  ca.id,
			Title:           ca.title,
			ProjectName:     ca.projName,
			ProjectPath:     ca.projPath,
			Source:          ca.source,
			Turns:           ca.turns,
			InputTokens:     ca.inTok,
			CacheReadTokens: ca.cacheTok,
			OutputTokens:    ca.outTok,
			EstCostUSD:      round2(ca.cost),
			CacheHitPercent: cacheHitPct(ca.inTok, ca.cacheTok),
			TopModel:        ParseModel(topM).Label,
			LastActive:      ca.lastActive.Format(time.RFC3339),
			IsSubagent:      ca.isSubagent,
		})
	}
	sort.Slice(convs, func(i, j int) bool {
		return convs[i].EstCostUSD > convs[j].EstCostUSD
	})
	if len(convs) > 35 {
		convs = convs[:35]
	}

	// Build distinct 5h sessions & ISO weekly windows across rangeEvents
	windows5h, heavy5h, capped5h, peak5h := buildHistorical5hWindows(rangeEvents, now.Location(), opts.Budget5hUSD)
	weeks, heavyW, cappedW, peakW, avgW := buildWeeklyWindows(rangeEvents, now.Location(), opts.BudgetWeeklyUSD)
	avgWeeklyPct := pctOf(avgW, opts.BudgetWeeklyUSD)

	recs := generateRecommendations(models, convs, windows5h, opts.Budget5hUSD, opts.BudgetWeeklyUSD, avgW, peak5h, heavy5h)

	return types.AIUsageReport{
		Days:               opts.Days,
		SourceFilter:       opts.SourceFilter,
		PlanPreset:         opts.PlanPreset,
		Budget5hUSD:        round2(opts.Budget5hUSD),
		BudgetWeeklyUSD:    round2(opts.BudgetWeeklyUSD),
		TotalConversations: len(convSeen),
		TotalTurns:         len(rangeEvents),
		InputTokens:        totalIn,
		CacheReadTokens:    totalCache,
		OutputTokens:       totalOut,
		CacheHitPercent:    cacheHitPct(totalIn, totalCache),
		EstTotalCostUSD:    round2(totalCost),
		Current5h:          current5h,
		CurrentWeek:        currentWeek,
		Total5hWindows:     len(windows5h),
		Heavy5hWindows:     heavy5h,
		Capped5hWindows:    capped5h,
		TotalWeeks:         len(weeks),
		HeavyWeeks:         heavyW,
		CappedWeeks:        cappedW,
		Peak5hUSD:          round2(peak5h),
		PeakWeeklyUSD:      round2(peakW),
		AvgWeeklyUSD:       round2(avgW),
		AvgWeeklyPercent:   round1(avgWeeklyPct),
		Projects:           projects,
		Models:             models,
		Daily:              daily,
		Windows5h:          windows5h,
		Weeks:              weeks,
		TopConversations:   convs,
		Recommendations:    recs,
		ModelOptions:       CatalogModelOptions(),
		SourcesSummary:     opts.SourcesSummary,
	}
}

// BuildProjectSummary computes a compact AI usage summary for a single local project path.
func BuildProjectSummary(allEvents []TurnEvent, projectPath string) types.ProjectAIUsageSummary {
	normTarget := config.NormalizePath(projectPath)
	out := types.ProjectAIUsageSummary{ProjectPath: projectPath}
	convs := map[string]bool{}
	modelCost := map[string]float64{}
	var last time.Time

	for _, ev := range allEvents {
		if ev.ProjectPath == "" || config.NormalizePath(ev.ProjectPath) != normTarget {
			continue
		}
		cost := EstimateCostUSD(ev.ModelID, ev.InputTokens, ev.CacheReadTokens, ev.OutputTokens)
		convs[ev.ConversationID] = true
		out.Turns++
		out.InputTokens += ev.InputTokens
		out.CacheReadTokens += ev.CacheReadTokens
		out.OutputTokens += ev.OutputTokens
		out.EstCostUSD += cost
		modelCost[ev.ModelID] += cost
		if ev.Timestamp.After(last) {
			last = ev.Timestamp
		}
	}
	out.Conversations = len(convs)
	out.EstCostUSD = round2(out.EstCostUSD)
	out.CacheHitPercent = cacheHitPct(out.InputTokens, out.CacheReadTokens)
	if topM := topKeyByCost(modelCost); topM != "" {
		out.TopModel = ParseModel(topM).Label
	}
	if !last.IsZero() {
		out.LastActive = last.Format(time.RFC3339)
	}
	return out
}

func buildRolling5hWindow(events []TurnEvent, now time.Time, budget5h float64) types.AIQuotaWindow {
	cutoff := now.Add(-5 * time.Hour)
	var slice []TurnEvent
	for _, ev := range events {
		if !ev.Timestamp.Before(cutoff) && !ev.Timestamp.After(now.Add(5*time.Minute)) {
			slice = append(slice, ev)
		}
	}
	w := summarizeWindow("current-5h", cutoff, now, "Last 5 Hours (Live)", slice, budget5h)

	// Calculate when the earliest 30-min burst exits the rolling 5-hour window
	if len(slice) > 0 {
		oldest := slice[0].Timestamp
		burstEnd := oldest.Add(30 * time.Minute)
		var dropUSD float64
		for _, ev := range slice {
			if ev.Timestamp.After(burstEnd) {
				break
			}
			dropUSD += EstimateCostUSD(ev.ModelID, ev.InputTokens, ev.CacheReadTokens, ev.OutputTokens)
		}
		mins := int(math.Ceil(oldest.Add(5 * time.Hour).Sub(now).Minutes()))
		if mins < 1 {
			mins = 1
		}
		w.NextDropInMinutes = mins
		w.NextDropUSD = round2(dropUSD)
	}
	return w
}

func buildRollingWeekWindow(events []TurnEvent, now time.Time, budgetWeekly float64) types.AIQuotaWindow {
	cutoff := now.AddDate(0, 0, -7)
	var slice []TurnEvent
	for _, ev := range events {
		if !ev.Timestamp.Before(cutoff) && !ev.Timestamp.After(now.Add(5*time.Minute)) {
			slice = append(slice, ev)
		}
	}
	return summarizeWindow("current-week", cutoff, now, "Last 7 Days (Rolling Week)", slice, budgetWeekly)
}

func buildHistorical5hWindows(
	events []TurnEvent,
	loc *time.Location,
	budget5h float64,
) (windows []types.AIQuotaWindow, heavy, capped int, peakUSD float64) {
	windows = make([]types.AIQuotaWindow, 0)
	if len(events) == 0 {
		return windows, 0, 0, 0
	}

	var curStart time.Time
	var curSlice []TurnEvent

	flush := func() {
		if len(curSlice) == 0 {
			return
		}
		end := curStart.Add(5 * time.Hour)
		lbl := curStart.In(loc).Format("2006-01-02 15:04") + " – " + end.In(loc).Format("15:04")
		w := summarizeWindow(curStart.Format(time.RFC3339), curStart, end, lbl, curSlice, budget5h)
		if w.HitWarning {
			heavy++
		}
		if w.HitCap {
			capped++
		}
		if w.EstCostUSD > peakUSD {
			peakUSD = w.EstCostUSD
		}
		windows = append(windows, w)
	}

	for _, ev := range events {
		if curStart.IsZero() || ev.Timestamp.Sub(curStart) >= 5*time.Hour {
			flush()
			curStart = ev.Timestamp
			curSlice = []TurnEvent{ev}
		} else {
			curSlice = append(curSlice, ev)
		}
	}
	flush()

	// Reverse so newest first, cap list at 50 for crisp UI
	for i, j := 0, len(windows)-1; i < j; i, j = i+1, j-1 {
		windows[i], windows[j] = windows[j], windows[i]
	}
	if len(windows) > 50 {
		windows = windows[:50]
	}
	return windows, heavy, capped, peakUSD
}

func buildWeeklyWindows(
	events []TurnEvent,
	loc *time.Location,
	budgetWeekly float64,
) (weeks []types.AIQuotaWindow, heavy, capped int, peakUSD, avgUSD float64) {
	weeks = make([]types.AIQuotaWindow, 0)
	if len(events) == 0 {
		return weeks, 0, 0, 0, 0
	}

	grouped := map[string][]TurnEvent{}
	weekStarts := map[string]time.Time{}
	for _, ev := range events {
		lt := ev.Timestamp.In(loc)
		yr, wk := lt.ISOWeek()
		key := fmt.Sprintf("%d-W%02d", yr, wk)
		grouped[key] = append(grouped[key], ev)
		if _, ok := weekStarts[key]; !ok {
			// Monday of that ISO week
			wd := (int(lt.Weekday()) + 6) % 7
			mon := time.Date(lt.Year(), lt.Month(), lt.Day()-wd, 0, 0, 0, 0, loc)
			weekStarts[key] = mon
		}
	}

	var keys []string
	for k := range grouped {
		keys = append(keys, k)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))

	var sumUSD float64
	for _, k := range keys {
		start := weekStarts[k]
		end := start.AddDate(0, 0, 7)
		lbl := fmt.Sprintf("%s (%s – %s)", k, start.Format("Jan 02"), end.AddDate(0, 0, -1).Format("Jan 02"))
		w := summarizeWindow(k, start, end, lbl, grouped[k], budgetWeekly)
		if w.HitWarning {
			heavy++
		}
		if w.HitCap {
			capped++
		}
		if w.EstCostUSD > peakUSD {
			peakUSD = w.EstCostUSD
		}
		sumUSD += w.EstCostUSD
		weeks = append(weeks, w)
	}
	if len(weeks) > 0 {
		avgUSD = sumUSD / float64(len(weeks))
	}
	return weeks, heavy, capped, peakUSD, avgUSD
}

func summarizeWindow(
	id string,
	start, end time.Time,
	label string,
	slice []TurnEvent,
	budgetUSD float64,
) types.AIQuotaWindow {
	var inTok, cacheTok, outTok int64
	var cost float64

	type driverAcc struct {
		projName string
		projPath string
		convID   string
		title    string
		model    string
		turns    int
		inTok    int64
		outTok   int64
		cost     float64
	}
	driversMap := map[string]*driverAcc{}

	for _, ev := range slice {
		c := EstimateCostUSD(ev.ModelID, ev.InputTokens, ev.CacheReadTokens, ev.OutputTokens)
		inTok += ev.InputTokens
		cacheTok += ev.CacheReadTokens
		outTok += ev.OutputTokens
		cost += c

		dKey := ev.ConversationID + "|" + ev.ModelID
		da := driversMap[dKey]
		if da == nil {
			da = &driverAcc{
				projName: ev.ProjectName,
				projPath: ev.ProjectPath,
				convID:   ev.ConversationID,
				title:    ev.Title,
				model:    ParseModel(ev.ModelID).Label,
			}
			driversMap[dKey] = da
		}
		da.turns++
		da.inTok += ev.InputTokens
		da.outTok += ev.OutputTokens
		da.cost += c
	}

	drivers := make([]types.AIWindowDriver, 0, len(driversMap))
	for _, da := range driversMap {
		drivers = append(drivers, types.AIWindowDriver{
			ProjectName:    da.projName,
			ProjectPath:    da.projPath,
			ConversationID: da.convID,
			Title:          da.title,
			Model:          da.model,
			Turns:          da.turns,
			InputTokens:    da.inTok,
			OutputTokens:   da.outTok,
			EstCostUSD:     round2(da.cost),
			SharePercent:   round1(pctOf(da.cost, cost)),
		})
	}
	sort.Slice(drivers, func(i, j int) bool {
		return drivers[i].EstCostUSD > drivers[j].EstCostUSD
	})
	if len(drivers) > 6 {
		drivers = drivers[:6]
	}

	bp := pctOf(cost, budgetUSD)
	return types.AIQuotaWindow{
		ID:              id,
		StartISO:        start.Format(time.RFC3339),
		EndISO:          end.Format(time.RFC3339),
		Label:           label,
		Turns:           len(slice),
		InputTokens:     inTok,
		CacheReadTokens: cacheTok,
		OutputTokens:    outTok,
		EstCostUSD:      round2(cost),
		BudgetPercent:   round1(bp),
		HitWarning:      bp >= 80,
		HitCap:          bp >= 100,
		TopDrivers:      drivers,
	}
}

func generateRecommendations(
	models []types.AIModelBreakdown,
	convs []types.AIConversationSummary,
	windows5h []types.AIQuotaWindow,
	budget5h, budgetWeekly, avgWeeklyUSD, peak5hUSD float64,
	heavy5h int,
) []types.AIRecommendation {
	recs := make([]types.AIRecommendation, 0)
	if len(models) == 0 {
		return recs
	}

	avgWeeklyPct := pctOf(avgWeeklyUSD, budgetWeekly)
	weeksFactor := 1.0
	if avgWeeklyUSD > 0 {
		// Approximate total weeks in range from total model cost / avgWeeklyUSD
		var tot float64
		for _, m := range models {
			tot += m.EstCostUSD
		}
		if tot > 0 {
			weeksFactor = math.Max(1.0, tot/avgWeeklyUSD)
		}
	}

	// 1. Quality Upgrade Opportunity when weekly quota has comfortable headroom (< 78%)
	if avgWeeklyPct > 0 && avgWeeklyPct < 78 {
		for _, m := range models {
			if m.SharePercent < 12 || m.Turns < 20 {
				continue
			}
			var targetID string
			switch {
			case strings.Contains(strings.ToLower(m.ModelID), "3.8-flash"):
				targetID = "gemini-4-hydrogen-medium"
			case strings.Contains(strings.ToLower(m.ModelID), "hydrogen"):
				targetID = "gemini-4-neon-medium"
			case strings.Contains(strings.ToLower(m.ModelID), "neon") && (m.Effort == "low" || m.Effort == "medium"):
				targetID = "gemini-4-neon-high"
			}
			if targetID == "" {
				continue
			}
			srcRate := ParseModel(m.ModelID)
			dstRate := ParseModel(targetID)
			mult := estimateTransitionMultiplier(m, srcRate, dstRate)
			if mult <= 1.05 {
				continue
			}
			modelWeeklyUSD := m.EstCostUSD / weeksFactor
			deltaWeekly := modelWeeklyUSD * (mult - 1.0)
			projWeeklyPct := pctOf(avgWeeklyUSD+deltaWeekly, budgetWeekly)
			if projWeeklyPct <= 95 {
				recs = append(recs, types.AIRecommendation{
					ID:                     "upgrade-" + m.ModelID,
					Kind:                   "upgrade_quality",
					Severity:               "opportunity",
					Title:                  fmt.Sprintf("Room to upgrade %s → %s", m.Label, dstRate.Label),
					Summary:                fmt.Sprintf("You average %.0f%% of your weekly quota. Switching from %s to %s costs ~%.2fx more (+$%.2f/wk), bringing average weekly usage to ~%.0f%% — still safely within budget while giving stronger reasoning and code quality.", avgWeeklyPct, m.Label, dstRate.Label, mult, deltaWeekly, projWeeklyPct),
					FromModel:              m.Label,
					ToModel:                dstRate.Label,
					CostMultiplier:         round2(mult),
					DeltaWeeklyUSD:         round2(deltaWeekly),
					ProjectedWeeklyPercent: round1(projWeeklyPct),
				})
				break
			}
		}
	}

	// 2. 5-Hour Spike Protection for heavy Neon XHigh / High / Carbon usage
	for _, m := range models {
		lower := strings.ToLower(m.ModelID)
		isHeavyTier := strings.Contains(lower, "carbon") ||
			(strings.Contains(lower, "neon") && (m.Effort == "xhigh" || m.Effort == "high"))
		if !isHeavyTier || m.Turns < 15 {
			continue
		}
		if heavy5h > 0 || peak5hUSD >= budget5h*0.75 {
			targetLabel := "Gemini 4 Hydrogen (Medium)"
			targetDesc := "Orchestrator or Gemini 4 Hydrogen (Medium)"
			savingsFactor := 0.45
			if m.Effort == "xhigh" {
				targetLabel = "Gemini 4 Neon (High)"
				targetDesc = "Gemini 4 Neon (High) or Orchestrator"
				savingsFactor = 0.35
			}
			weeklySaved := (m.EstCostUSD / weeksFactor) * savingsFactor
			recs = append(recs, types.AIRecommendation{
				ID:             "protect-5h-" + m.ModelID,
				Kind:           "save_5h",
				Severity:       "warn",
				Title:          fmt.Sprintf("Protect 5h bursts: %s averages %.0f output tok/turn", m.Label, m.AvgOutputPerTurn),
				Summary:        fmt.Sprintf("You hit %d heavy 5-hour window(s) (peak $%.2f). %s accounts for %.0f%% of spend (%d turns). Routing routine execution steps to %s cuts 5h burst burn by ~%.0f%% (~$%.2f/wk) while preserving top-tier planning.", heavy5h, peak5hUSD, m.Label, m.SharePercent, m.Turns, targetDesc, savingsFactor*100, weeklySaved),
				FromModel:      m.Label,
				ToModel:        targetLabel,
				CostMultiplier: round2(1.0 - savingsFactor),
				DeltaWeeklyUSD: round2(-weeklySaved),
			})
			break
		}
	}

	// 3. Context bloat / low cache-hit recommendation
	for _, c := range convs {
		if c.Turns < 10 {
			continue
		}
		avgFreshIn := float64(c.InputTokens) / float64(c.Turns)
		if c.CacheHitPercent < 78 || avgFreshIn > 15000 {
			recs = append(recs, types.AIRecommendation{
				ID:       "context-" + shortID(c.ConversationID),
				Kind:     "reduce_context",
				Severity: "tip",
				Title:    fmt.Sprintf("High fresh input in \"%s\" (%s)", truncateText(c.Title, 38), c.ProjectName),
				Summary:  fmt.Sprintf("This thread averaged ~%.1fk fresh input tokens/turn (cache hit %.0f%%, est. $%.2f). Running /compact or splitting long threads into fresh sessions significantly slows 5-hour quota drain.", avgFreshIn/1000.0, c.CacheHitPercent, c.EstCostUSD),
			})
			break
		}
	}

	// 4. Peak 5-hour window root-cause summary
	if len(windows5h) > 0 {
		var peakWin *types.AIQuotaWindow
		for i := range windows5h {
			if peakWin == nil || windows5h[i].EstCostUSD > peakWin.EstCostUSD {
				peakWin = &windows5h[i]
			}
		}
		if peakWin != nil && len(peakWin.TopDrivers) > 0 && peakWin.BudgetPercent >= 50 {
			top := peakWin.TopDrivers[0]
			recs = append(recs, types.AIRecommendation{
				ID:       "peak-5h-driver",
				Kind:     "orchestrator",
				Severity: "tip",
				Title:    fmt.Sprintf("Biggest 5h window (%.0f%% of cap): %s", peakWin.BudgetPercent, top.ProjectName),
				Summary:  fmt.Sprintf("During %s, \"%s\" on %s drove %.0f%% of the entire window ($%.2f across %d turns). Click that window below to inspect the full driver breakdown.", peakWin.Label, truncateText(top.Title, 42), top.Model, top.SharePercent, top.EstCostUSD, top.Turns),
			})
		}
	}

	return recs
}

func estimateTransitionMultiplier(m types.AIModelBreakdown, src, dst ModelRate) float64 {
	if m.EstCostUSD <= 0 {
		return 1.0
	}
	effortRatio := 1.0
	if src.EffortFactor > 0 && dst.EffortFactor > 0 {
		effortRatio = dst.EffortFactor / src.EffortFactor
	}
	projectedOut := float64(m.OutputTokens) * effortRatio
	projectedCost := (float64(m.InputTokens)*dst.InputRatePerM +
		float64(m.CacheReadTokens)*dst.CacheRatePerM +
		projectedOut*dst.OutputRatePerM) / 1_000_000.0
	return projectedCost / m.EstCostUSD
}

func topKeyByCost(m map[string]float64) string {
	bestKey := ""
	bestVal := -1.0
	for k, v := range m {
		if v > bestVal {
			bestVal = v
			bestKey = k
		}
	}
	return bestKey
}

func cacheHitPct(inputTokens, cacheReadTokens int64) float64 {
	total := inputTokens + cacheReadTokens
	if total <= 0 {
		return 0
	}
	return round1((float64(cacheReadTokens) / float64(total)) * 100.0)
}

func pctOf(part, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return (part / total) * 100.0
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }

func truncateText(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
