package service

import (
	"log"
	"time"

	"github.com/berezovskyi/domain-monitor/configuration"
)

type domainAlertMailer interface {
	SendAlert(to, fqdn string, expiry time.Time) error
	SendRenewal(to, fqdn string, expiry time.Time) error
}

func (s *ServicesWhois) CheckAlerts(domains configuration.DomainConfiguration, alerts configuration.AlertsConfiguration, mailer domainAlertMailer) {
	for _, domain := range domains.DomainFile.Domains {
		if domain.Alerts {
			s.checkDomainAlerts(domain.FQDN, alerts, mailer, (*configuration.WhoisCache).Refresh)
		}
	}
}

func (s *ServicesWhois) checkDomainAlerts(fqdn string, alerts configuration.AlertsConfiguration, mailer domainAlertMailer, refresh func(*configuration.WhoisCache) error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry := s.store.Get(fqdn)
	if entry == nil {
		return
	}
	for entry.RenewalPending || len(dueAlerts(entry, alerts, time.Now())) > 0 {
		sendNext := confirmAndSendAlert(entry, alerts, mailer, refresh)
		s.store.Flush()
		if !sendNext {
			return
		}
	}
}

// Return whether to consider another expiration alert in this check.
func confirmAndSendAlert(entry *configuration.WhoisCache, alerts configuration.AlertsConfiguration, mailer domainAlertMailer, refresh func(*configuration.WhoisCache) error) bool {
	err := refresh(entry)
	expiry := entry.Expiration()
	if err != nil || entry.NxDomain || expiry.IsZero() {
		return false
	}

	now := time.Now()
	if entry.RenewalPending && expiry.After(now) {
		if err := mailer.SendRenewal(alerts.Admin, entry.FQDN, expiry); err != nil {
			log.Printf("Failed to send renewal notice for %s: %s", entry.FQDN, err)
			return false
		}
		entry.RenewalPending = false
		return false
	}

	due := dueAlerts(entry, alerts, now)
	if len(due) == 0 {
		return false
	}
	alert := due[0]
	if err := mailer.SendAlert(alerts.Admin, entry.FQDN, expiry); err != nil {
		log.Printf("Failed to send %s for %s: %s", alert, entry.FQDN, err)
		return false
	}
	entry.MarkAlertSent(alert)
	return true
}

func dueAlerts(entry *configuration.WhoisCache, alerts configuration.AlertsConfiguration, now time.Time) []configuration.Alert {
	expiry := entry.Expiration()
	if expiry.IsZero() {
		return nil
	}
	days := expiry.Sub(now).Hours() / 24
	thresholds := []struct {
		days    float64
		alert   configuration.Alert
		enabled bool
		sent    bool
	}{
		{60, configuration.Alert2Months, alerts.Send2MonthAlert, entry.Sent2MonthAlert},
		{30, configuration.Alert1Month, alerts.Send1MonthAlert, entry.Sent1MonthAlert},
		{14, configuration.Alert2Weeks, alerts.Send2WeekAlert, entry.Sent2WeekAlert},
		{7, configuration.Alert1Week, alerts.Send1WeekAlert, entry.Sent1WeekAlert},
		{3, configuration.Alert3Days, alerts.Send3DayAlert, entry.Sent3DayAlert},
	}
	var due []configuration.Alert
	for _, threshold := range thresholds {
		if days <= threshold.days && threshold.enabled && !threshold.sent {
			due = append(due, threshold.alert)
		}
	}
	// A threshold email counts as today's reminder.
	if len(due) == 0 && alerts.SendDailyExpiryAlert && days > 0 && days <= 7 {
		year, month, day := entry.LastAlertSent.Date()
		if todayYear, todayMonth, todayDay := now.Date(); year != todayYear || month != todayMonth || day != todayDay {
			due = append(due, configuration.AlertDaily)
		}
	}
	return due
}
