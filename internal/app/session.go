package app

import "time"

func newSessionStore() *sessionStore {
	return &sessionStore{
		sessions:           make(map[string]session),
		userTokens:         make(map[int64]string),
		pendingDailyScores: make(map[string]pendingDailyScore),
	}
}

func (s *sessionStore) create(u user) string {
	token := randomHex(32)
	s.mu.Lock()
	if oldToken, ok := s.userTokens[u.ID]; ok {
		delete(s.sessions, oldToken)
		delete(s.pendingDailyScores, oldToken)
	}
	s.sessions[token] = session{UserID: u.ID, Nickname: u.Nickname, PlayerKey: u.PlayerKey, ExpiresAt: time.Now().Add(defaultTokenTTL)}
	s.userTokens[u.ID] = token
	s.mu.Unlock()
	return token
}

func (s *sessionStore) get(token string) (session, bool) {
	s.mu.RLock()
	current, ok := s.sessions[token]
	s.mu.RUnlock()
	if !ok {
		return session{}, false
	}
	if time.Now().After(current.ExpiresAt) {
		s.mu.Lock()
		delete(s.sessions, token)
		if currentToken, ok := s.userTokens[current.UserID]; ok && currentToken == token {
			delete(s.userTokens, current.UserID)
		}
		delete(s.pendingDailyScores, token)
		s.mu.Unlock()
		return session{}, false
	}
	return current, true
}

func (s *sessionStore) setPendingDailyScore(token, boardName string, score int64, filterData0 int, ttl time.Duration) {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	s.mu.Lock()
	s.pendingDailyScores[token] = pendingDailyScore{BoardName: boardName, Score: score, FilterData0: filterData0, ExpiresAt: time.Now().Add(ttl)}
	s.mu.Unlock()
}

func (s *sessionStore) getPendingDailyScore(token string) (pendingDailyScore, bool) {
	s.mu.RLock()
	item, ok := s.pendingDailyScores[token]
	s.mu.RUnlock()
	if !ok {
		return pendingDailyScore{}, false
	}
	if time.Now().After(item.ExpiresAt) {
		s.mu.Lock()
		delete(s.pendingDailyScores, token)
		s.mu.Unlock()
		return pendingDailyScore{}, false
	}
	return item, true
}

func (s *sessionStore) deletePendingDailyScore(token string) {
	s.mu.Lock()
	delete(s.pendingDailyScores, token)
	s.mu.Unlock()
}

func (s *sessionStore) deletePendingDailyScoresByChallengeUID(challengeUID string) {
	if challengeUID == "" {
		return
	}
	s.mu.Lock()
	for token, item := range s.pendingDailyScores {
		parts, err := parseDailyBoardName(item.BoardName)
		if err != nil {
			continue
		}
		if parts.ChallengeUID == challengeUID {
			delete(s.pendingDailyScores, token)
		}
	}
	s.mu.Unlock()
}
