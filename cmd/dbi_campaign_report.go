package main

// DBI fork (David-Borck/listmonk): Campaigns > Analytics shows newsletter-suite's campaign report
// (internal/suitereport) as a native admin page, with listmonk's own views and clicks per day beside it.

import (
	"time"

	"github.com/knadh/listmonk/internal/suitereport"
	"github.com/knadh/listmonk/models"
)

type dayCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type campaignReportView struct {
	adminView

	Campaigns []suitereport.Campaign
	Report    *suitereport.Report
	Timeline  struct{ Views, Clicks []dayCount }
	NotFound  bool
	// The suite did not answer; the page shows a notice instead of figures.
	Unavailable bool
}

// suiteReportsURL is newsletter-suite's report listener; LISTMONK_app__suite_reports_url overrides it.
func suiteReportsURL() string {
	if u := ko.String("app.suite_reports_url"); u != "" {
		return u
	}
	return "http://newsletter-suite-suite-1:8081"
}

// campaignTimeline is listmonk's own views and clicks per day, from the campaign's start to its last event,
// with the days in between filled with 0 so both series share the dates.
func (a *App) campaignTimeline(id int, started time.Time) (views, clicks []dayCount, err error) {
	start := time.Date(started.Year(), started.Month(), started.Day(), 0, 0, 0, 0, started.Location())
	var (
		from = start.Format("2006-01-02 15:04:05")
		to   = time.Now().Add(24 * time.Hour).Format("2006-01-02 15:04:05")
		rows [2][]models.CampaignAnalyticsCount
	)
	for i, typ := range []string{models.AnalyticsTypeTotalViews, models.AnalyticsTypeTotalClicks} {
		if rows[i], err = a.core.GetCampaignAnalyticsCounts([]int{id}, typ, from, to, models.AnalyticsIntervalDay); err != nil {
			return nil, nil, err
		}
	}

	last := start.Format(time.DateOnly)
	byDay := [2]map[string]int{{}, {}}
	for i := range rows {
		for _, r := range rows[i] {
			// The bucket carries the database's offset, so its date is the database's local day.
			day := r.Timestamp.Format(time.DateOnly)
			byDay[i][day] += r.Count
			last = max(last, day)
		}
	}
	for d := start; d.Format(time.DateOnly) <= last; d = d.AddDate(0, 0, 1) {
		day := d.Format(time.DateOnly)
		views = append(views, dayCount{day, byDay[0][day]})
		clicks = append(clicks, dayCount{day, byDay[1][day]})
	}
	return views, clicks, nil
}
