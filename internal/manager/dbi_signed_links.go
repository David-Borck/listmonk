package manager

// DBI fork: signed tracking links.
//
// listmonk's own host is only reachable inside the office LAN. Recipients' clicks land on a public relay
// (proprelay on Hetzner, src/webhook/tracking.rs) that has no access to listmonk's database, so the link itself carries
// the target URL plus an HMAC over "linkUUID|url". The relay checks the signature, redirects at once and
// queues the click for listmonk. listmonk ignores the query string, so the same link works inside the LAN.
//
// The signature format is a contract with proprelay's sign_tracked_link (src/webhook/tracking.rs);
// TestSignLinkContract pins it.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
)

// SignLink returns base64url(HMAC-SHA256(key, linkUUID + "|" + target))[:16 bytes], unpadded.
func SignLink(key, linkUUID, target string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(linkUUID + "|" + target))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:16])
}

// linkTrackURL builds a tracking link; with a signing key set it appends the signature and the target.
func (m *Manager) linkTrackURL(linkUUID, target, campUUID, subUUID string) string {
	u := fmt.Sprintf(m.cfg.LinkTrackURL, linkUUID, campUUID, subUUID)
	if m.cfg.LinkSigningKey == "" {
		return u
	}
	return u + "?s=" + SignLink(m.cfg.LinkSigningKey, linkUUID, target) + "&u=" + url.QueryEscape(target)
}
