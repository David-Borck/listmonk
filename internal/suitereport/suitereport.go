// Package suitereport reads newsletter-suite's campaign reports. DBI fork (David-Borck/listmonk): the suite
// computes the figures (src/report/build-campaign-report.ts there) and serves them as JSON on /reports.json
// and /reports/<id>.json; Campaigns > Analytics renders them.
package suitereport

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// Field names match the suite's camelCase JSON case-insensitively; only snake_case ones need a tag.
type Campaign struct {
	ID        int
	Name      string
	Subject   string
	Status    string
	StartedAt time.Time `json:"started_at"`
	Sent      int
	Views     int
	Clicks    int
	Bounces   int
}

type Bounces struct {
	Hard, Soft, SoftEvents, Complaints, BlockedComplaints int
	Reasons                                               []struct {
		Reason     string
		Hard, Soft int
	}
}

// NewComplaints leaves out the complaints Mailgun answered from its block list instead of sending.
func (b Bounces) NewComplaints() int { return b.Complaints - b.BlockedComplaints }

type Figures struct {
	Sent, Delivered, Unsubscribes int
	Bounces                       Bounces
	// nil for campaigns sent while individual tracking was off.
	UniqueOpens, UniqueClicks *int
}

// List is the part of the campaign that went to one of its lists.
type List struct {
	ID      int
	Name    string
	Figures Figures
}

type Report struct {
	Campaign  Campaign
	Anonymous bool
	Total     Figures
	Lists     []List
}

// The suite builds a report from a dozen listmonk API calls, so allow it some time.
var client = &http.Client{Timeout: 30 * time.Second}

// Get decodes the suite's answer at baseURL+path into out. found is false when the suite answers 404.
func Get(baseURL, path string, out any) (found bool, err error) {
	resp, err := client.Get(strings.TrimRight(baseURL, "/") + path)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		return true, json.NewDecoder(resp.Body).Decode(out)
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("GET %s: %s", path, resp.Status)
}

var german = message.NewPrinter(language.German)

// number unwraps the suite's nullable counts; ok is false for null.
func number(v any) (n int, ok bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case *int:
		if x != nil {
			return *x, true
		}
	}
	return 0, false
}

// Count formats a count the German way (1.000), "–" when it is unknown. The page is German like the suite's report.
func Count(v any) string {
	n, ok := number(v)
	if !ok {
		return "–"
	}
	return german.Sprintf("%d", n)
}

// Rate is part/whole as "99,70 %", "–" when the part is unknown or there is nothing to divide by.
func Rate(part, whole any) string {
	p, ok := number(part)
	w, wok := number(whole)
	if !ok || !wok || w == 0 {
		return "–"
	}
	return german.Sprintf("%.2f %%", float64(p)*100/float64(w))
}
