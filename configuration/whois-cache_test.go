package configuration

import (
	"testing"
	"time"

	whoisparser "github.com/likexian/whois-parser"
)

func TestRenewalResetsExpirationAlerts(t *testing.T) {
	now := time.Now()
	previous := now.Add(time.Hour)
	extended := now.AddDate(1, 0, 0)
	entry := WhoisCache{
		WhoisInfo:     whoisparser.WhoisInfo{Domain: &whoisparser.Domain{ExpirationDateInTime: &previous}},
		Sent3DayAlert: true, LastAlertSent: now, NxDomain: true,
	}

	if err := entry.updateWhois(whoisparser.WhoisInfo{}, now); err == nil || !entry.Expiration().Equal(previous) {
		t.Fatal("incomplete WHOIS should preserve the last known expiration")
	}
	info := whoisparser.WhoisInfo{Domain: &whoisparser.Domain{ExpirationDateInTime: &extended}}
	if err := entry.updateWhois(info, now); err != nil {
		t.Fatal(err)
	}
	if !entry.RenewalPending || entry.Sent3DayAlert || !entry.LastAlertSent.IsZero() || entry.NxDomain || !entry.Expiration().Equal(extended) {
		t.Fatalf("unexpected state after renewal: %+v", entry)
	}

	entry.RenewalPending = false
	if err := entry.updateWhois(info, now); err != nil {
		t.Fatal(err)
	}
	if entry.RenewalPending {
		t.Fatal("an unchanged expiration should not queue another renewal notice")
	}
}
