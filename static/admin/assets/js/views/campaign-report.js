import { lineChart } from '../charts.js';

// DBI fork: the campaign report's views and clicks per day (cmd/dbi_campaign_report.go).
const t = window._campaignTimeline || {};
lineChart('chart-timeline', t.Views, t.Clicks);
