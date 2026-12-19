package service

import (
	"sync"

	"github.com/berezovskyi/domain-monitor/configuration"
)

type ServicesWhois struct {
	mu    sync.Mutex
	store configuration.WhoisCacheStorage
}

func NewWhoisService(store configuration.WhoisCacheStorage) *ServicesWhois {
	return &ServicesWhois{store: store}
}

func (s *ServicesWhois) GetWhois(fqdn string, noCache bool) (configuration.WhoisCache, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry := s.store.Get(fqdn)
	if entry == nil {
		err := s.store.Add(fqdn)
		return *s.store.Get(fqdn), err
	}
	if noCache {
		err := entry.Refresh()
		s.store.Flush()
		return *entry, err
	}
	return *entry, nil
}

func (s *ServicesWhois) RefreshWithDomains(domains configuration.DomainConfiguration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.store.RefreshWithDomains(domains)
}
