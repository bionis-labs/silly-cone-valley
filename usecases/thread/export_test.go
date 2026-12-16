package thread

func (s *Service) DeliveryLockCount() int {
	count := 0
	s.delivery.Range(func(any, any) bool {
		count++
		return true
	})
	return count
}

func (s *Service) Idle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.running
}
