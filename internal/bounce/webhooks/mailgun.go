package webhooks

// DBI fork: Mailgun bounce webhooks.
//
// Mailgun posts to the public relay (proprelay on hooks.david-borck.de), because listmonk runs only inside the
// office LAN. The office's relay-pull replays each request here with X-Relay-Received-At, so the signature's age
// is measured from when the relay received it. The classification is the policy newsletter-suite applied before
// (its spec §7.2); TestClassifyMailgun holds the agreed cases.

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/knadh/listmonk/models"
)

// mailgunMaxSignatureAge refuses signatures older (or newer) than 15 minutes.
const mailgunMaxSignatureAge = 15 * 60

type mailgunNotif struct {
	Signature struct {
		Timestamp string `json:"timestamp"`
		Token     string `json:"token"`
		Signature string `json:"signature"`
	} `json:"signature"`
	EventData json.RawMessage `json:"event-data"`
}

type mailgunEvent struct {
	Event         string         `json:"event"`
	Timestamp     float64        `json:"timestamp"`
	Recipient     string         `json:"recipient"`
	Severity      string         `json:"severity"`
	Reason        string         `json:"reason"`
	UserVariables map[string]any `json:"user-variables"`
}

// Mailgun handles Mailgun webhook notifications.
type Mailgun struct {
	signingKey []byte
}

func NewMailgun(signingKey []byte) *Mailgun {
	return &Mailgun{signingKey: signingKey}
}

// ProcessBounce verifies and classifies one Mailgun webhook. relayReceivedAt is the X-Relay-Received-At header
// (unix seconds), empty for a request Mailgun sent directly. Events that record nothing return no bounces.
func (m *Mailgun) ProcessBounce(body []byte, relayReceivedAt string) ([]models.Bounce, error) {
	var n mailgunNotif
	if err := json.Unmarshal(body, &n); err != nil {
		return nil, fmt.Errorf("error unmarshalling mailgun notification: %v", err)
	}

	// shortcut: X-Relay-Received-At is trusted, so listmonk's webhook route must stay unreachable from the internet
	// (only relay-pull may call it); add a token-reuse check if that ever changes.
	if err := verifyMailgunSignature(m.signingKey, n.Signature.Timestamp, n.Signature.Token, n.Signature.Signature,
		relayReceivedAt, time.Now()); err != nil {
		return nil, err
	}

	var ev mailgunEvent
	if err := json.Unmarshal(n.EventData, &ev); err != nil {
		return nil, fmt.Errorf("error unmarshalling mailgun event-data: %v", err)
	}
	if ev.Recipient == "" {
		return nil, errors.New("mailgun event without recipient")
	}

	typ := classifyMailgun(ev.Event, ev.Severity, ev.Reason)
	if typ == "" {
		return nil, nil
	}

	campUUID, _ := ev.UserVariables["campaign_uuid"].(string)

	var createdAt time.Time
	if ev.Timestamp > 0 {
		sec, frac := math.Modf(ev.Timestamp)
		createdAt = time.Unix(int64(sec), int64(frac*1e9))
	}

	return []models.Bounce{{
		Email:        strings.ToLower(ev.Recipient),
		CampaignUUID: campUUID,
		Type:         typ,
		Source:       "mailgun",
		Meta:         n.EventData,
		CreatedAt:    createdAt,
	}}, nil
}

// verifyMailgunSignature checks hex(HMAC-SHA256(key, timestamp+token)) and the signature's age, measured from
// relayReceivedAt when set, otherwise from now.
func verifyMailgunSignature(key []byte, timestamp, token, signature, relayReceivedAt string, now time.Time) error {
	if len(key) == 0 {
		return errors.New("mailgun signing key is not configured")
	}

	signedAt, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return errors.New("invalid mailgun signature timestamp")
	}

	ref := now.Unix()
	if relayReceivedAt != "" {
		if ref, err = strconv.ParseInt(relayReceivedAt, 10, 64); err != nil {
			return errors.New("invalid X-Relay-Received-At")
		}
	}
	if ref-signedAt > mailgunMaxSignatureAge || signedAt-ref > mailgunMaxSignatureAge {
		return errors.New("mailgun signature timestamp expired")
	}

	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(timestamp + token))
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(signature)) != 1 {
		return errors.New("invalid mailgun signature")
	}

	return nil
}

// classifyMailgun maps a Mailgun event to a listmonk bounce type; "" records nothing.
func classifyMailgun(event, severity, reason string) string {
	switch event {
	case "complained":
		return models.BounceTypeComplaint
	case "failed":
	default:
		// delivered, opened, clicked, accepted, ...: listmonk tracks opens and clicks itself.
		return ""
	}

	// Without an explicit "permanent", Mailgun may still retry, so it never counts as hard.
	if severity != "permanent" {
		return models.BounceTypeSoft
	}

	switch reason {
	case "suppress-complaint":
		return models.BounceTypeComplaint
	case "bounce", "suppress-bounce":
		return models.BounceTypeHard
	}

	// Other permanent reasons ("generic", "old", "esp-block", ...) can be sender-side, so they never blocklist.
	return ""
}
