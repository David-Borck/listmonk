package manager

import "testing"

const contractSignature = "nnL5ti7tHHLHXuME4oVIzg"

// The same vector is asserted in proprelay's src/webhook/tracking.rs (matches_the_listmonk_forks_signature).
func TestSignLinkContract(t *testing.T) {
	got := SignLink("test-key", "9b1f6f3c-5d2a-4e8b-a1c7-3f0e2d4b6a81", "https://david-borck.de/immobilien/?a=1&b=2")
	if got != contractSignature {
		t.Fatalf("SignLink = %q, want %q", got, contractSignature)
	}
}

func TestLinkTrackURL(t *testing.T) {
	m := &Manager{cfg: Config{LinkTrackURL: "https://n.example/link/%s/%s/%s"}}
	if got := m.linkTrackURL("L", "https://x.example/?a=1", "C", "S"); got != "https://n.example/link/L/C/S" {
		t.Fatalf("unsigned: %q", got)
	}

	m.cfg.LinkSigningKey = "test-key"
	want := "https://n.example/link/L/C/S?s=" + SignLink("test-key", "L", "https://x.example/?a=1") + "&u=https%3A%2F%2Fx.example%2F%3Fa%3D1"
	if got := m.linkTrackURL("L", "https://x.example/?a=1", "C", "S"); got != want {
		t.Fatalf("signed: %q, want %q", got, want)
	}
}
