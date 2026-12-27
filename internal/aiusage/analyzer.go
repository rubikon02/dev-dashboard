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

var effortOrder = map[string]int{
	"xhigh":   0,
	"high":    1,
	"medium":  2,
	"low":     3,
	"default": 4,
}

// ReportOptions controls time window, source filter, quota cycles, and subscription ROI calculation.
type ReportOptions struct {
	Days               int       // 0 = all time, 7, 30, 90
	SourceFilter       string    // "all" | "antigravity" | "local-ai"
	PlanPreset         string    // "pro" | "ultra" | "custom"
	Budget5hUSD        float64   // API-equivalent USD budget for 5h cycle
	BudgetWeeklyUSD    float64   // API-equivalent USD budget for weekly cycle
	Quota5hResetAt     time.Time // optional synced next 5h reset timestamp
	QuotaWeeklyResetAt time.Time // optional synced next weekly reset timestamp
	SubLabel           string
	SubPrice           float64
	SubCurrency        string
	ExchangeRateToUSD  float64
	SourcesSummary     string
	Now                time.Time
}

// BuildReport produces complete token analytics, active 5h/weekly cycles, grouped model families,
// Orchestrator stats, Local AI savings, and subscription ROI.
func BuildReport(allEvents []TurnEvent, opts ReportOptions) types.AIUsageReport {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	if opts.Budget5hUSD <= 0 {
		opts.Budget5hUSD = 25.0
	}
	if opts.BudgetWeeklyUSD <= 0 {
		opts.BudgetWeeklyUSD = 160.0
	}
	if opts.SourceFilter == "" {
		opts.SourceFilter = "all"
	}
	if opts.PlanPreset == "" {
		opts.PlanPreset = "pro"
	}
	if opts.SubLabel == "" {
		opts.SubLabel = "Google AI Pro (Student)"
	}
	if opts.SubPrice <= 0 {
		opts.SubPrice = 23.99
	}
	if opts.SubCurrency == "" {
		opts.SubCurrency = "PLN"
	}
	if opts.ExchangeRateToUSD <= 0 {
		opts.ExchangeRateToUSD = 4.0
	}

	// Separate cloud events strictly for Antigravity quota calculations (Local AI NEVER consumes cloud quota)
	cloudEvents := make([]TurnEvent, 0, len(allEvents))
	sourceFiltered := make([]TurnEvent, 0, len(allEvents))
	for _, ev := range allEvents {
		if ev.Source == "antigravity" {
			cloudEvents = append(cloudEvents, ev)
		}
		if opts.SourceFilter != "all" && ev.Source != opts.SourceFilter {
			continue
		}
		sourceFiltered = append(sourceFiltered, ev)
	}

	current5h := buildActive5hCycle(cloudEvents, now, opts.Budget5hUSD, opts.Quota5hResetAt)
	currentWeek := buildActiveWeeklyCycle(cloudEvents, now, opts.BudgetWeeklyUSD, opts.QuotaWeeklyResetAt)

	var cutoff time.Time
	if opts.Days > 0 {
		cutoff = now.AddDate(0, 0, -opts.Days)
	}
	rangeEvents := make([]TurnEvent, 0, len(sourceFiltered))
	rangeCloudEvents := make([]TurnEvent, 0, len(cloudEvents))
	for _, ev := range sourceFiltered {
		if !cutoff.IsZero() && ev.Timestamp.Before(cutoff) {
			continue
		}
		rangeEvents = append(rangeEvents, ev)
	}
	for _, ev := range cloudEvents {
		if !cutoff.IsZero() && ev.Timestamp.Before(cutoff) {
			continue
		}
		rangeCloudEvents = append(rangeCloudEvents, ev)
	}

	var totalIn, totalCache, totalOut int64
	var totalCost float64
	convSeen := map[string]bool{}

	type projAcc struct {
		name       string
		path       string
		mapped     bool
		convs      map[string]bool
		turns      int
		inTok      int64
		cacheTok   int64
		outTok     int64
		cost       float64
		modelCost  map[string]float64
		lastActive time.Time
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
		id             string
		title          string
		projName       string
		projPath       string
		source         string
		isSubagent     bool
		isOrchestrator bool
		turns          int
		inTok          int64
		cacheTok       int64
		outTok         int64
		cost           float64
		modelCost      map[string]float64
		lastActive     time.Time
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

		mID := ev.ModelID
		if mID == "" {
			mID = "antigravity-legacy"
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

		ca := convMap[ev.ConversationID]
		if ca == nil {
			ca = &convAcc{
				id:             ev.ConversationID,
				title:          ev.Title,
				projName:       ev.ProjectName,
				projPath:       ev.ProjectPath,
				source:         ev.Source,
				isSubagent:     ev.IsSubagent,
				isOrchestrator: ev.IsOrchestrator,
				modelCost:      map[string]float64{},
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

	modelFamilies := buildModelFamilies(rangeEvents, totalCost)
	orchStats := buildOrchestratorStats(rangeCloudEvents)
	localSummary := buildLocalSummary(rangeEvents, opts.ExchangeRateToUSD)
	roi := buildSubscriptionROI(allEvents, now, opts)

	daily := make([]types.AIDailyUsage, 0, len(dailyMap))
	for _, d := range dailyMap {
		d.EstCostUSD = round2(d.EstCostUSD)
		daily = append(daily, *d)
	}
	sort.Slice(daily, func(i, j int) bool {
		return daily[i].Date < daily[j].Date
	})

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
			IsOrchestrator:  ca.isOrchestrator,
		})
	}
	sort.Slice(convs, func(i, j int) bool {
		return convs[i].EstCostUSD > convs[j].EstCostUSD
	})
	if len(convs) > 35 {
		convs = convs[:35]
	}

	windows5h, heavy5h, capped5h, peak5h := buildHistorical5hWindows(rangeCloudEvents, now.Location(), opts.Budget5hUSD)
	weeks, heavyW, cappedW, peakW, avgW := buildWeeklyWindows(rangeCloudEvents, now.Location(), opts.BudgetWeeklyUSD)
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
		ModelFamilies:      modelFamilies,
		Orchestrator:       orchStats,
		LocalAI:            localSummary,
		ROI:                roi,
		Daily:              daily,
		Windows5h:          windows5h,
		Weeks:              weeks,
		TopConversations:   convs,
		Recommendations:    recs,
		ModelOptions:       CatalogModelOptions(),
		SourcesSummary:     opts.SourcesSummary,
	}
}

// ComputeWindowSpend calculates exact Antigravity spend inside a specific [start, end] time interval.
func ComputeWindowSpend(events []TurnEvent, start, end time.Time) (spendUSD float64, turns int) {
	for _, ev := range events {
		if ev.Source != "antigravity" {
			continue
		}
		if !ev.Timestamp.Before(start) && !ev.Timestamp.After(end) {
			spendUSD += EstimateCostUSD(ev.ModelID, ev.InputTokens, ev.CacheReadTokens, ev.OutputTokens)
			turns++
		}
	}
	return spendUSD, turns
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

func buildActive5hCycle(cloudEvents []TurnEvent, now time.Time, budget5h float64, syncedResetAt time.Time) types.AIQuotaWindow {
	// 1. If user synced an exact reset time from Antigravity UI and it is still in the future
	if !syncedResetAt.IsZero() && now.Before(syncedResetAt) {
		start := syncedResetAt.Add(-5 * time.Hour)
		var slice []TurnEvent
		for _, ev := range cloudEvents {
			if !ev.Timestamp.Before(start) && !ev.Timestamp.After(now.Add(5*time.Minute)) {
				slice = append(slice, ev)
			}
		}
		w := summarizeWindow("current-5h", start, syncedResetAt, "Active 5-Hour Cycle", slice, budget5h)
		w.CycleSynced = true
		w.ResetAtISO = syncedResetAt.Format(time.RFC3339)
		mins := int(math.Ceil(syncedResetAt.Sub(now).Minutes()))
		if mins < 1 {
			mins = 1
		}
		w.ResetInMinutes = mins
		return w
	}

	// 2. Otherwise forward-chain 5h cycles from events (each starts at the first turn after prevStart+5h)
	var cycleStart time.Time
	var cycleSlice []TurnEvent
	for _, ev := range cloudEvents {
		if ev.Timestamp.After(now.Add(5 * time.Minute)) {
			continue
		}
		if cycleStart.IsZero() || ev.Timestamp.Sub(cycleStart) >= 5*time.Hour {
			cycleStart = ev.Timestamp
			cycleSlice = []TurnEvent{ev}
		} else {
			cycleSlice = append(cycleSlice, ev)
		}
	}

	if !cycleStart.IsZero() && now.Before(cycleStart.Add(5*time.Hour)) {
		resetAt := cycleStart.Add(5 * time.Hour)
		w := summarizeWindow("current-5h", cycleStart, resetAt, "Active 5-Hour Cycle", cycleSlice, budget5h)
		w.ResetAtISO = resetAt.Format(time.RFC3339)
		mins := int(math.Ceil(resetAt.Sub(now).Minutes()))
		if mins < 1 {
			mins = 1
		}
		w.ResetInMinutes = mins
		return w
	}

	// No active cycle — completely fresh
	return summarizeWindow("current-5h", now.Add(-5*time.Hour), now, "Active 5-Hour Cycle", nil, budget5h)
}

func buildActiveWeeklyCycle(cloudEvents []TurnEvent, now time.Time, budgetWeekly float64, syncedResetAt time.Time) types.AIQuotaWindow {
	if !syncedResetAt.IsZero() {
		resetAt := syncedResetAt
		for !now.Before(resetAt) {
			resetAt = resetAt.AddDate(0, 0, 7)
		}
		start := resetAt.AddDate(0, 0, -7)
		var slice []TurnEvent
		for _, ev := range cloudEvents {
			if !ev.Timestamp.Before(start) && !ev.Timestamp.After(now.Add(5*time.Minute)) {
				slice = append(slice, ev)
			}
		}
		w := summarizeWindow("current-week", start, resetAt, "Active Weekly Cycle", slice, budgetWeekly)
		w.CycleSynced = true
		w.ResetAtISO = resetAt.Format(time.RFC3339)
		mins := int(math.Ceil(resetAt.Sub(now).Minutes()))
		if mins < 1 {
			mins = 1
		}
		w.ResetInMinutes = mins
		return w
	}

	cutoff := now.AddDate(0, 0, -7)
	var slice []TurnEvent
	for _, ev := range cloudEvents {
		if !ev.Timestamp.Before(cutoff) && !ev.Timestamp.After(now.Add(5*time.Minute)) {
			slice = append(slice, ev)
		}
	}
	return summarizeWindow("current-week", cutoff, now, "Last 7 Days (Rolling Week)", slice, budgetWeekly)
}

func buildModelFamilies(events []TurnEvent, totalCost float64) []types.AIModelFamilyGroup {
	type effAcc struct {
		modelID  string
		effort   string
		label    string
		turns    int
		inTok    int64
		cacheTok int64
		outTok   int64
		cost     float64
		inRate   float64
		caRate   float64
		outRate  float64
	}
	type famAcc struct {
		family   string
		source   string
		isLocal  bool
		turns    int
		inTok    int64
		cacheTok int64
		outTok   int64
		cost     float64
		efforts  map[string]*effAcc
	}

	famMap := map[string]*famAcc{}
	for _, ev := range events {
		r := ParseModel(ev.ModelID)
		fKey := ev.Source + "|" + r.Family
		fa := famMap[fKey]
		if fa == nil {
			fa = &famAcc{
				family:  r.Family,
				source:  ev.Source,
				isLocal: ev.Source == "local-ai" || r.IsLocal,
				efforts: map[string]*effAcc{},
			}
			famMap[fKey] = fa
		}
		c := EstimateCostUSD(ev.ModelID, ev.InputTokens, ev.CacheReadTokens, ev.OutputTokens)
		fa.turns++
		fa.inTok += ev.InputTokens
		fa.cacheTok += ev.CacheReadTokens
		fa.outTok += ev.OutputTokens
		fa.cost += c

		ea := fa.efforts[r.Effort]
		if ea == nil {
			ea = &effAcc{
				modelID: ev.ModelID,
				effort:  r.Effort,
				label:   r.EffortLabel,
				inRate:  r.InputRatePerM,
				caRate:  r.CacheRatePerM,
				outRate: r.OutputRatePerM,
			}
			fa.efforts[r.Effort] = ea
		}
		ea.turns++
		ea.inTok += ev.InputTokens
		ea.cacheTok += ev.CacheReadTokens
		ea.outTok += ev.OutputTokens
		ea.cost += c
	}

	out := make([]types.AIModelFamilyGroup, 0, len(famMap))
	for _, fa := range famMap {
		effs := make([]types.AIEffortBreakdown, 0, len(fa.efforts))
		for _, ea := range fa.efforts {
			avgO := 0.0
			if ea.turns > 0 {
				avgO = math.Round(float64(ea.outTok) / float64(ea.turns))
			}
			effs = append(effs, types.AIEffortBreakdown{
				ModelID:              ea.modelID,
				Effort:               ea.effort,
				EffortLabel:          ea.label,
				Turns:                ea.turns,
				InputTokens:          ea.inTok,
				CacheReadTokens:      ea.cacheTok,
				OutputTokens:         ea.outTok,
				EstCostUSD:           round2(ea.cost),
				ShareOfFamilyPercent: round1(pctOf(ea.cost, fa.cost)),
				ShareOfTotalPercent:  round1(pctOf(ea.cost, totalCost)),
				AvgOutputPerTurn:     avgO,
				InputRatePerM:        ea.inRate,
				CacheRatePerM:        ea.caRate,
				OutputRatePerM:       ea.outRate,
			})
		}
		sort.Slice(effs, func(i, j int) bool {
			oi, ok1 := effortOrder[effs[i].Effort]
			oj, ok2 := effortOrder[effs[j].Effort]
			if !ok1 {
				oi = 99
			}
			if !ok2 {
				oj = 99
			}
			return oi < oj
		})
		avgFamOut := 0.0
		if fa.turns > 0 {
			avgFamOut = math.Round(float64(fa.outTok) / float64(fa.turns))
		}
		out = append(out, types.AIModelFamilyGroup{
			Family:           fa.family,
			Source:           fa.source,
			IsLocal:          fa.isLocal,
			Turns:            fa.turns,
			InputTokens:      fa.inTok,
			CacheReadTokens:  fa.cacheTok,
			OutputTokens:     fa.outTok,
			EstCostUSD:       round2(fa.cost),
			SharePercent:     round1(pctOf(fa.cost, totalCost)),
			AvgOutputPerTurn: avgFamOut,
			Efforts:          effs,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].EstCostUSD > out[j].EstCostUSD
	})
	for i := range out {
		out[i].Color = aiProjectColors[i%len(aiProjectColors)]
	}
	return out
}

func buildOrchestratorStats(cloudEvents []TurnEvent) types.AIOrchestratorStats {
	stats := types.AIOrchestratorStats{
		PlannerModels:     []string{},
		ExecutorModels:    []string{},
		PlannerBreakdown:  []types.AIOrchestratorRoleItem{},
		ExecutorBreakdown: []types.AIOrchestratorRoleItem{},
	}
	type roleAcc struct {
		family   string
		effort   string
		effLabel string
		label    string
		turns    int
		inTok    int64
		cacheTok int64
		outTok   int64
		cost     float64
	}
	plannerMap := map[string]*roleAcc{}
	executorMap := map[string]*roleAcc{}

	var totalCloudCost float64
	convs := map[string]bool{}
	plannerSeen := map[string]bool{}
	executorSeen := map[string]bool{}
	convPlannerModel := map[string]string{}
	convPlannerCost := map[string]map[string]float64{}

	for _, ev := range cloudEvents {
		c := EstimateCostUSD(ev.ModelID, ev.InputTokens, ev.CacheReadTokens, ev.OutputTokens)
		totalCloudCost += c
		if !ev.IsOrchestrator {
			continue
		}
		if ev.OrchestratorRole == "planner" {
			if convPlannerCost[ev.ConversationID] == nil {
				convPlannerCost[ev.ConversationID] = map[string]float64{}
			}
			convPlannerCost[ev.ConversationID][ev.ModelID] += c
		}
	}
	for cid, mc := range convPlannerCost {
		convPlannerModel[cid] = topKeyByCost(mc)
	}

	var saved float64
	for _, ev := range cloudEvents {
		if !ev.IsOrchestrator {
			continue
		}
		c := EstimateCostUSD(ev.ModelID, ev.InputTokens, ev.CacheReadTokens, ev.OutputTokens)
		convs[ev.ConversationID] = true
		stats.TotalTurns++
		stats.TotalCostUSD += c
		r := ParseModel(ev.ModelID)
		k := r.Family + "|" + r.Effort

		if ev.OrchestratorRole == "planner" {
			stats.PlannerTurns++
			stats.PlannerCostUSD += c
			plannerSeen[r.Label] = true
			ra := plannerMap[k]
			if ra == nil {
				ra = &roleAcc{family: r.Family, effort: r.Effort, effLabel: r.EffortLabel, label: r.Label}
				plannerMap[k] = ra
			}
			ra.turns++
			ra.inTok += ev.InputTokens
			ra.cacheTok += ev.CacheReadTokens
			ra.outTok += ev.OutputTokens
			ra.cost += c
		} else if ev.OrchestratorRole == "executor" {
			stats.ExecutorTurns++
			stats.ExecutorCostUSD += c
			executorSeen[r.Label] = true
			ra := executorMap[k]
			if ra == nil {
				ra = &roleAcc{family: r.Family, effort: r.Effort, effLabel: r.EffortLabel, label: r.Label}
				executorMap[k] = ra
			}
			ra.turns++
			ra.inTok += ev.InputTokens
			ra.cacheTok += ev.CacheReadTokens
			ra.outTok += ev.OutputTokens
			ra.cost += c

			plannerID := convPlannerModel[ev.ConversationID]
			if plannerID == "" {
				plannerID = "gemini-4-neon-high"
			}
			hypothetical := EstimateCostUSD(plannerID, ev.InputTokens, ev.CacheReadTokens, ev.OutputTokens)
			if hypothetical > c {
				saved += hypothetical - c
			}
		}
	}

	finalizeRole := func(m map[string]*roleAcc, roleTotal float64) []types.AIOrchestratorRoleItem {
		out := make([]types.AIOrchestratorRoleItem, 0, len(m))
		for _, ra := range m {
			out = append(out, types.AIOrchestratorRoleItem{
				Family:          ra.family,
				Effort:          ra.effort,
				EffortLabel:     ra.effLabel,
				Label:           ra.label,
				Turns:           ra.turns,
				InputTokens:     ra.inTok,
				CacheReadTokens: ra.cacheTok,
				OutputTokens:    ra.outTok,
				EstCostUSD:      round2(ra.cost),
				ShareOfRolePct:  round1(pctOf(ra.cost, roleTotal)),
			})
		}
		sort.Slice(out, func(i, j int) bool {
			oi, ok1 := effortOrder[out[i].Effort]
			oj, ok2 := effortOrder[out[j].Effort]
			if !ok1 {
				oi = 99
			}
			if !ok2 {
				oj = 99
			}
			if oi != oj {
				return oi < oj
			}
			if out[i].Family != out[j].Family {
				return out[i].Family < out[j].Family
			}
			return out[i].EstCostUSD > out[j].EstCostUSD
		})
		return out
	}

	for m := range plannerSeen {
		stats.PlannerModels = append(stats.PlannerModels, m)
	}
	for m := range executorSeen {
		stats.ExecutorModels = append(stats.ExecutorModels, m)
	}
	sort.Strings(stats.PlannerModels)
	sort.Strings(stats.ExecutorModels)

	stats.Conversations = len(convs)
	stats.PlannerBreakdown = finalizeRole(plannerMap, stats.PlannerCostUSD)
	stats.ExecutorBreakdown = finalizeRole(executorMap, stats.ExecutorCostUSD)
	stats.PlannerCostUSD = round2(stats.PlannerCostUSD)
	stats.ExecutorCostUSD = round2(stats.ExecutorCostUSD)
	stats.TotalCostUSD = round2(stats.TotalCostUSD)
	stats.EstimatedSavedUSD = round2(saved)
	stats.ShareOfCloudPercent = round1(pctOf(stats.TotalCostUSD, totalCloudCost))
	return stats
}

func buildLocalSummary(events []TurnEvent, fxRate float64) types.AILocalSummary {
	out := types.AILocalSummary{
		Sources: []string{},
	}
	convs := map[string]bool{}
	sources := map[string]bool{}
	modelCost := map[string]float64{}

	for _, ev := range events {
		if ev.Source != "local-ai" {
			continue
		}
		convs[ev.ConversationID] = true
		if ev.LocalProvider != "" {
			sources[ev.LocalProvider] = true
		} else {
			sources["local-ai"] = true
		}
		c := EstimateCostUSD(ev.ModelID, ev.InputTokens, ev.CacheReadTokens, ev.OutputTokens)
		out.Turns++
		out.InputTokens += ev.InputTokens
		out.CacheReadTokens += ev.CacheReadTokens
		out.OutputTokens += ev.OutputTokens
		out.ReasoningTokens += ev.ThoughtTokens
		out.CloudEquivalentUSD += c
		modelCost[ev.ModelID] += c
	}

	out.Conversations = len(convs)
	out.CloudEquivalentUSD = round2(out.CloudEquivalentUSD)
	out.CloudEquivalentLocal = round2(out.CloudEquivalentUSD * fxRate)
	if top := topKeyByCost(modelCost); top != "" {
		out.TopModel = ParseModel(top).Label
	}
	for s := range sources {
		out.Sources = append(out.Sources, s)
	}
	sort.Strings(out.Sources)
	return out
}

func buildSubscriptionROI(allEvents []TurnEvent, now time.Time, opts ReportOptions) types.AISubscriptionROI {
	cutoff := now.AddDate(0, 0, -30)
	var ag30, local30 float64
	for _, ev := range allEvents {
		if ev.Timestamp.Before(cutoff) {
			continue
		}
		c := EstimateCostUSD(ev.ModelID, ev.InputTokens, ev.CacheReadTokens, ev.OutputTokens)
		if ev.Source == "local-ai" {
			local30 += c
		} else if ev.Source == "antigravity" {
			ag30 += c
		}
	}
	priceUSD := opts.SubPrice / math.Max(0.01, opts.ExchangeRateToUSD)
	valMult := 0.0
	combMult := 0.0
	if priceUSD > 0 {
		valMult = ag30 / priceUSD
		combMult = (ag30 + local30) / priceUSD
	}
	return types.AISubscriptionROI{
		PlanLabel:           opts.SubLabel,
		MonthlyPrice:        round2(opts.SubPrice),
		Currency:            opts.SubCurrency,
		ExchangeRateToUSD:   opts.ExchangeRateToUSD,
		MonthlyPriceUSD:     round2(priceUSD),
		Antigravity30dUSD:   round2(ag30),
		Antigravity30dLocal: round2(ag30 * opts.ExchangeRateToUSD),
		ValueMultiplier:     round1(valMult),
		LocalAI30dUSD:       round2(local30),
		LocalAI30dLocal:     round2(local30 * opts.ExchangeRateToUSD),
		Combined30dUSD:      round2(ag30 + local30),
		CombinedMultiplier:  round1(combMult),
	}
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
		var tot float64
		for _, m := range models {
			if m.Source == "antigravity" {
				tot += m.EstCostUSD
			}
		}
		if tot > 0 {
			weeksFactor = math.Max(1.0, tot/avgWeeklyUSD)
		}
	}

	if avgWeeklyPct > 0 && avgWeeklyPct < 78 {
		for _, m := range models {
			if m.Source != "antigravity" || m.SharePercent < 12 || m.Turns < 20 {
				continue
			}
			var targetID string
			switch {
			case strings.Contains(strings.ToLower(m.ModelID), "3.8-flash"):
				targetID = "gemini-4-helium-high"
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
					Summary:                fmt.Sprintf("You average %.0f%% of your weekly quota. Switching from %s to %s costs ~%.2fx more (+$%.2f/wk), bringing average weekly usage to ~%.0f%% — still safely within budget.", avgWeeklyPct, m.Label, dstRate.Label, mult, deltaWeekly, projWeeklyPct),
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

	for _, m := range models {
		if m.Source != "antigravity" {
			continue
		}
		lower := strings.ToLower(m.ModelID)
		isHeavyTier := strings.Contains(lower, "carbon") ||
			(strings.Contains(lower, "neon") && (m.Effort == "xhigh" || m.Effort == "high"))
		if !isHeavyTier || m.Turns < 15 {
			continue
		}
		if heavy5h > 0 || peak5hUSD >= budget5h*0.75 {
			targetLabel := "Gemini 4 Helium (High)"
			targetDesc := "Orchestrator (Neon + Helium)"
			savingsFactor := 0.45
			if m.Effort == "xhigh" {
				targetLabel = "Gemini 4 Neon (High)"
				targetDesc = "Orchestrator (Neon High + Helium)"
				savingsFactor = 0.35
			}
			weeklySaved := (m.EstCostUSD / weeksFactor) * savingsFactor
			recs = append(recs, types.AIRecommendation{
				ID:             "protect-5h-" + m.ModelID,
				Kind:           "save_5h",
				Severity:       "warn",
				Title:          fmt.Sprintf("Protect 5h bursts: %s averages %.0f output tok/turn", m.Label, m.AvgOutputPerTurn),
				Summary:        fmt.Sprintf("You hit %d heavy 5-hour cycle(s) (peak $%.2f). %s accounts for %.0f%% of spend (%d turns). Routing execution turns via %s cuts 5h burst burn by ~%.0f%% (~$%.2f/wk).", heavy5h, peak5hUSD, m.Label, m.SharePercent, m.Turns, targetDesc, savingsFactor*100, weeklySaved),
				FromModel:      m.Label,
				ToModel:        targetLabel,
				CostMultiplier: round2(1.0 - savingsFactor),
				DeltaWeeklyUSD: round2(-weeklySaved),
			})
			break
		}
	}

	for _, c := range convs {
		if c.Source != "antigravity" || c.Turns < 10 {
			continue
		}
		avgFreshIn := float64(c.InputTokens) / float64(c.Turns)
		if c.CacheHitPercent < 78 || avgFreshIn > 15000 {
			recs = append(recs, types.AIRecommendation{
				ID:       "context-" + shortID(c.ConversationID),
				Kind:     "reduce_context",
				Severity: "tip",
				Title:    fmt.Sprintf("High fresh input in \"%s\" (%s)", truncateText(c.Title, 38), c.ProjectName),
				Summary:  fmt.Sprintf("This thread averaged ~%.1fk fresh input tokens/turn (cache hit %.0f%%, est. $%.2f). Running /compact or starting fresh sessions slows 5-hour quota drain.", avgFreshIn/1000.0, c.CacheHitPercent, c.EstCostUSD),
			})
			break
		}
	}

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
				Title:    fmt.Sprintf("Biggest 5h cycle (%.0f%% of cap): %s", peakWin.BudgetPercent, top.ProjectName),
				Summary:  fmt.Sprintf("During %s, \"%s\" on %s drove %.0f%% of the cycle ($%.2f across %d turns).", peakWin.Label, truncateText(top.Title, 42), top.Model, top.SharePercent, top.EstCostUSD, top.Turns),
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

func cacheHitPct(freshIn, cacheRead int64) float64 {
	tot := freshIn + cacheRead
	if tot <= 0 {
		return 0
	}
	return round1((float64(cacheRead) / float64(tot)) * 100.0)
}

func pctOf(part, whole float64) float64 {
	if whole <= 0 {
		return 0
	}
	return (part / whole) * 100.0
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func truncateText(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen-1]) + "…"
}
