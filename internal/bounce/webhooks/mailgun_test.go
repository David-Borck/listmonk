package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/knadh/listmonk/models"
)

// Computed independently with Node: createHmac("sha256","key-test").update("1762000000"+"tok-123").digest("hex").
const mailgunVector = "bd73bdf5cd9877516168efc8ad076a0940baf54a6dc7c0a488a677425d3720a3"

func TestVerifyMailgunSignature(t *testing.T) {
	key := []byte("key-test")
	signedAt := time.Unix(1762000000, 0)

	cases := []struct {
		name, sig, relayReceivedAt string
		now                        time.Time
		ok                         bool
	}{
		{"valid", mailgunVector, "", signedAt.Add(time.Minute), true},
		{"wrong signature", "00" + mailgunVector[2:], "", signedAt, false},
		{"older than 15 minutes", mailgunVector, "", signedAt.Add(16 * time.Minute), false},
		{"from the future", mailgunVector, "", signedAt.Add(-16 * time.Minute), false},
		{"late replay, but the relay received it in time", mailgunVector, "1762000060", signedAt.Add(48 * time.Hour), true},
		{"the relay received it too late", mailgunVector, "1762001000", signedAt, false},
		{"garbage relay header", mailgunVector, "soon", signedAt, false},
	}
	for _, c := range cases {
		err := verifyMailgunSignature(key, "1762000000", "tok-123", c.sig, c.relayReceivedAt, c.now)
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok=%v", c.name, err, c.ok)
		}
	}

	if verifyMailgunSignature(nil, "1762000000", "tok-123", mailgunVector, "", signedAt) == nil {
		t.Error("an empty key must refuse everything")
	}
}

// The agreed cases, ported from newsletter-suite tests/rules/classify-mailgun-event.test.ts.
func TestClassifyMailgun(t *testing.T) {
	cases := []struct{ name, event, severity, reason, want string }{
		{"delivered", "delivered", "", "", ""},
		{"permanent bounce", "failed", "permanent", "bounce", models.BounceTypeHard},
		{"Mailgun suppressed an address that bounced before", "failed", "permanent", "suppress-bounce", models.BounceTypeHard},
		{"Mailgun suppressed an address that complained before", "failed", "permanent", "suppress-complaint", models.BounceTypeComplaint},
		{"temporary failure", "failed", "temporary", "generic", models.BounceTypeSoft},
		{"failure without severity is not trusted as permanent", "failed", "", "", models.BounceTypeSoft},
		{"permanent failure for a reason that can be sender-side", "failed", "permanent", "generic", ""},
		{"spam complaint", "complained", "", "", models.BounceTypeComplaint},
		{"open (listmonk tracks opens)", "opened", "", "", ""},
		{"accepted", "accepted", "", "", ""},
	}
	for _, c := range cases {
		if got := classifyMailgun(c.event, c.severity, c.reason); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestMailgunProcessBounce(t *testing.T) {
	key := "key-test"
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(ts + "tok"))
	body := func(eventData string) []byte {
		return []byte(fmt.Sprintf(`{"signature":{"timestamp":%q,"token":"tok","signature":%q},"event-data":%s}`,
			ts, hex.EncodeToString(mac.Sum(nil)), eventData))
	}
	m := NewMailgun([]byte(key))

	eventData := `{"event":"failed","severity":"permanent","reason":"bounce","timestamp":1762000000.5,` +
		`"recipient":"Max@Example.com","user-variables":{"campaign_uuid":"c-uuid","subscriber_uuid":"s-uuid"}}`
	bs, err := m.ProcessBounce(body(eventData), "")
	if err != nil || len(bs) != 1 {
		t.Fatalf("got %v, %v", bs, err)
	}
	b := bs[0]
	if b.Email != "max@example.com" || b.CampaignUUID != "c-uuid" || b.Type != models.BounceTypeHard ||
		b.Source != "mailgun" || string(b.Meta) != eventData || b.CreatedAt.Unix() != 1762000000 {
		t.Errorf("unexpected bounce: %+v", b)
	}

	if bs, err := m.ProcessBounce(body(`{"event":"delivered","recipient":"a@b.c"}`), ""); err != nil || len(bs) != 0 {
		t.Errorf("delivered must record nothing: %v, %v", bs, err)
	}
	if _, err := m.ProcessBounce(body(`{"event":"complained"}`), ""); err == nil {
		t.Error("an event without recipient must be refused")
	}
	if _, err := m.ProcessBounce([]byte(`{"signature":{"timestamp":"1","token":"x","signature":"y"},"event-data":{}}`), ""); err == nil {
		t.Error("a bad signature must be refused")
	}
}
