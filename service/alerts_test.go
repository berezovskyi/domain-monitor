package service

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/berezovskyi/domain-monitor/configuration"
	whoisparser "github.com/likexian/whois-parser"
)

type recordingMailer struct {
	events *[]string
	err    error
}

func (m recordingMailer) SendAlert(_, _ string, _ time.Time) error {
	*m.events = append(*m.events, "alert")
	return m.err
}

func (m recordingMailer) SendRenewal(_, _ string, _ time.Time) error {
	*m.events = append(*m.events, "renewal")
	return m.err
}

func TestCheckDomainAlerts(t *testing.T) {
	now := time.Now()
	cachedExpiry := now.Add(48 * time.Hour)
	renewedExpiry := now.AddDate(1, 0, 0)
	alerts := configuration.AlertsConfiguration{Send1MonthAlert: true, Send3DayAlert: true, SendDailyExpiryAlert: true}

	for _, tc := range []struct {
		name        string
		expiry      time.Time
		freshExpiry time.Time
		lookupErr   error
		mailErr     error
		pending     bool
		want        []string
		wantPending bool
	}{
		{name: "fresh lookup before each message", expiry: cachedExpiry, freshExpiry: cachedExpiry, want: []string{"lookup", "alert", "lookup", "alert"}},
		{name: "failed WHOIS suppresses alert", expiry: cachedExpiry, freshExpiry: cachedExpiry, lookupErr: errors.New("unavailable"), want: []string{"lookup"}},
		{name: "fresh date cancels stale alert", expiry: cachedExpiry, freshExpiry: renewedExpiry, want: []string{"lookup"}},
		{name: "nothing due skips lookup", expiry: renewedExpiry},
		{name: "renewal already found at scheduled refresh", expiry: renewedExpiry, freshExpiry: renewedExpiry, pending: true, want: []string{"lookup", "renewal"}},
		{name: "failed renewal remains pending", expiry: renewedExpiry, freshExpiry: renewedExpiry, pending: true, mailErr: errors.New("unavailable"), want: []string{"lookup", "renewal"}, wantPending: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const fqdn = "example.com"
			store := configuration.DefaultWhoisCacheStorage(filepath.Join(t.TempDir(), "cache.yaml"))
			store.FileContents.Entries = []configuration.WhoisCache{{
				FQDN: fqdn, RenewalPending: tc.pending,
				WhoisInfo: whoisparser.WhoisInfo{Domain: &whoisparser.Domain{ExpirationDateInTime: &tc.expiry}},
			}}
			s := NewWhoisService(store)
			var events []string
			s.checkDomainAlerts(fqdn, alerts, recordingMailer{events: &events, err: tc.mailErr}, func(entry *configuration.WhoisCache) error {
				events = append(events, "lookup")
				entry.WhoisInfo.Domain.ExpirationDateInTime = &tc.freshExpiry
				return tc.lookupErr
			})
			if !reflect.DeepEqual(events, tc.want) {
				t.Fatalf("events = %v, want %v", events, tc.want)
			}
			if got := s.store.Get(fqdn).RenewalPending; got != tc.wantPending {
				t.Fatalf("renewal pending = %v, want %v", got, tc.wantPending)
			}
		})
	}
}
