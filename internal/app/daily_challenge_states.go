package app

import (
	"database/sql"
	"errors"
	"strconv"
)

const maxDailyChallengeTries = 3

var errDailyChallengeTriesExhausted = errors.New("no remaining tries")

type dailyChallengePlayerState struct {
	ChallengeUID    string
	UserID          string
	NbTries         int
	NbTriesFinished int
	TryInProgress   bool
	CreatedAt       int64
	UpdatedAt       int64
}

func (s *server) getDailyChallengePlayerState(challengeUID string, userID int64) (dailyChallengePlayerState, error) {
	var item dailyChallengePlayerState
	lookupUserID := strconv.FormatInt(userID, 10)
	var tryInProgress int
	err := s.db.QueryRow(`
SELECT challenge_uid, user_id, nb_tries, nb_tries_finished, try_in_progress, created_at, updated_at
FROM daily_challenge_player_states
WHERE challenge_uid = ? AND user_id = ?
`, challengeUID, lookupUserID).Scan(&item.ChallengeUID, &item.UserID, &item.NbTries, &item.NbTriesFinished, &tryInProgress, &item.CreatedAt, &item.UpdatedAt)
	if err == sql.ErrNoRows {
		return dailyChallengePlayerState{ChallengeUID: challengeUID, UserID: lookupUserID, NbTries: 0, NbTriesFinished: 0}, nil
	}
	item.TryInProgress = tryInProgress == 1
	return item, err
}

func (s *server) listDailyChallengePlayerStates(userID int64) (map[string]dailyChallengePlayerState, error) {
	rows, err := s.db.Query(`
SELECT challenge_uid, user_id, nb_tries, nb_tries_finished, try_in_progress, created_at, updated_at
FROM daily_challenge_player_states
WHERE user_id = ?
`, strconv.FormatInt(userID, 10))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make(map[string]dailyChallengePlayerState)
	for rows.Next() {
		var item dailyChallengePlayerState
		var tryInProgress int
		if err := rows.Scan(&item.ChallengeUID, &item.UserID, &item.NbTries, &item.NbTriesFinished, &tryInProgress, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.TryInProgress = tryInProgress == 1
		items[item.ChallengeUID] = item
	}
	return items, rows.Err()
}

func (s *server) incrementDailyChallengeNbTries(challengeUID string, userID int64) (dailyChallengePlayerState, error) {
	now := nowUnix()
	lookupUserID := strconv.FormatInt(userID, 10)
	state, err := s.getDailyChallengePlayerState(challengeUID, userID)
	if err != nil {
		return dailyChallengePlayerState{}, err
	}
	if state.UserID == "" {
		state.UserID = lookupUserID
	}
	if state.TryInProgress {
		return state, nil
	}
	if state.NbTries >= maxDailyChallengeTries {
		return state, errDailyChallengeTriesExhausted
	}
	_, err = s.db.Exec(`
INSERT INTO daily_challenge_player_states (challenge_uid, user_id, nb_tries, nb_tries_finished, try_in_progress, current_special_idx, created_at, updated_at)
VALUES (?, ?, ?, ?, 1, 0, ?, ?)
ON CONFLICT(challenge_uid, user_id) DO UPDATE SET
	nb_tries = excluded.nb_tries,
	nb_tries_finished = excluded.nb_tries_finished,
	try_in_progress = 1,
	current_special_idx = 0,
	updated_at = excluded.updated_at
`, challengeUID, lookupUserID, state.NbTries+1, state.NbTriesFinished, now, now)
	if err != nil {
		return dailyChallengePlayerState{}, err
	}
	return s.getDailyChallengePlayerState(challengeUID, userID)
}

func (s *server) incrementDailyChallengeNbTriesFinished(challengeUID string, userID int64) (dailyChallengePlayerState, error) {
	now := nowUnix()
	lookupUserID := strconv.FormatInt(userID, 10)
	state, err := s.getDailyChallengePlayerState(challengeUID, userID)
	if err != nil {
		return dailyChallengePlayerState{}, err
	}
	if state.UserID == "" {
		state.UserID = lookupUserID
	}
	if !state.TryInProgress {
		return state, nil
	}
	_, err = s.db.Exec(`
INSERT INTO daily_challenge_player_states (challenge_uid, user_id, nb_tries, nb_tries_finished, try_in_progress, created_at, updated_at)
VALUES (?, ?, ?, 1, 0, ?, ?)
ON CONFLICT(challenge_uid, user_id) DO UPDATE SET
	nb_tries = excluded.nb_tries,
	nb_tries_finished = nb_tries_finished + 1,
	try_in_progress = 0,
	updated_at = excluded.updated_at
`, challengeUID, lookupUserID, state.NbTries, now, now)
	if err != nil {
		return dailyChallengePlayerState{}, err
	}
	return s.getDailyChallengePlayerState(challengeUID, userID)
}
