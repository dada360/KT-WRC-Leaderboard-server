package app

import (
	"database/sql"
	_ "modernc.org/sqlite"
)

func initDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}

	schema := `
PRAGMA journal_mode=WAL;
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY,
	platform_user_id TEXT NOT NULL UNIQUE,
	nickname TEXT NOT NULL,
	player_key TEXT NOT NULL,
	platform TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS ip_whitelist_rules (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	rule_text TEXT NOT NULL UNIQUE,
	rule_type TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'active',
	note TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ip_whitelist_rules_status ON ip_whitelist_rules(status);
CREATE TABLE IF NOT EXISTS ranking_scores (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	board_name TEXT NOT NULL,
	user_id TEXT NOT NULL,
	platform_user_id TEXT NOT NULL DEFAULT '',
	nickname TEXT NOT NULL DEFAULT '',
	filter_data_0 INTEGER NOT NULL DEFAULT 0,
	score INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	UNIQUE(board_name, user_id)
);
CREATE INDEX IF NOT EXISTS idx_ranking_scores_board_score ON ranking_scores(board_name, score ASC, updated_at ASC, user_id ASC);
CREATE INDEX IF NOT EXISTS idx_ranking_scores_user_board ON ranking_scores(user_id, board_name);
CREATE TABLE IF NOT EXISTS daily_challenges (
	uid TEXT PRIMARY KEY,
	rally_id INTEGER NOT NULL,
	ss INTEGER NOT NULL,
	time_of_day INTEGER NOT NULL,
	weather INTEGER NOT NULL,
	team INTEGER NOT NULL DEFAULT 0,
	team_category INTEGER NOT NULL DEFAULT 0,
	position INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_daily_challenges_position ON daily_challenges(position);
CREATE TABLE IF NOT EXISTS daily_challenge_scores (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	challenge_uid TEXT NOT NULL,
	group_id INTEGER NOT NULL,
	rally_id INTEGER NOT NULL,
	ss INTEGER NOT NULL,
	user_id TEXT NOT NULL,
	platform_user_id TEXT NOT NULL DEFAULT '',
	nickname TEXT NOT NULL DEFAULT '',
	filter_data_0 INTEGER NOT NULL DEFAULT 0,
	score INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	UNIQUE(challenge_uid, group_id, rally_id, ss, user_id)
);
CREATE INDEX IF NOT EXISTS idx_daily_challenge_scores_lookup ON daily_challenge_scores(challenge_uid, group_id, rally_id, ss, score ASC, updated_at ASC, user_id ASC);
CREATE TABLE IF NOT EXISTS daily_challenge_score_submissions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	challenge_uid TEXT NOT NULL,
	group_id INTEGER NOT NULL,
	rally_id INTEGER NOT NULL,
	ss INTEGER NOT NULL,
	user_id TEXT NOT NULL,
	platform_user_id TEXT NOT NULL DEFAULT '',
	nickname TEXT NOT NULL DEFAULT '',
	filter_data_0 INTEGER NOT NULL DEFAULT 0,
	score INTEGER NOT NULL,
	is_better INTEGER NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_daily_challenge_score_submissions_lookup ON daily_challenge_score_submissions(challenge_uid, group_id, rally_id, ss, user_id, created_at DESC);
CREATE TABLE IF NOT EXISTS daily_challenge_player_states (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	challenge_uid TEXT NOT NULL,
	user_id TEXT NOT NULL,
	nb_tries INTEGER NOT NULL DEFAULT 0,
	nb_tries_finished INTEGER NOT NULL DEFAULT 0,
	try_in_progress INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	UNIQUE(challenge_uid, user_id)
);
CREATE INDEX IF NOT EXISTS idx_daily_challenge_player_states_lookup ON daily_challenge_player_states(challenge_uid, user_id);
CREATE TABLE IF NOT EXISTS daily_rotation_settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	enabled INTEGER NOT NULL DEFAULT 1,
	rally_ids TEXT NOT NULL DEFAULT '',
	weathers TEXT NOT NULL DEFAULT '0',
	time_of_days TEXT NOT NULL DEFAULT '0,1,2,3',
	updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS daily_rotation_periods (
	period_key TEXT NOT NULL,
	challenge_uid TEXT NOT NULL,
	rally_id INTEGER NOT NULL,
	ss INTEGER NOT NULL,
	weather INTEGER NOT NULL,
	time_of_day INTEGER NOT NULL,
	source TEXT NOT NULL DEFAULT 'auto',
	created_at INTEGER NOT NULL,
	PRIMARY KEY (period_key, challenge_uid)
);
CREATE INDEX IF NOT EXISTS idx_daily_rotation_periods_created ON daily_rotation_periods(created_at DESC);
CREATE TABLE IF NOT EXISTS liveries (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	uid TEXT NOT NULL UNIQUE,
	owner_user_id INTEGER NOT NULL,
	shape INTEGER NOT NULL,
	sticker_dlc INTEGER NOT NULL DEFAULT 0,
	name TEXT NOT NULL,
	livery_index INTEGER NOT NULL,
	parts_count INTEGER NOT NULL DEFAULT 0,
	data_path TEXT NOT NULL,
	thumbnail_path TEXT NOT NULL,
	texture_path TEXT NOT NULL,
	download_token TEXT NOT NULL,
	is_shared INTEGER NOT NULL DEFAULT 1,
	like_count INTEGER NOT NULL DEFAULT 0,
	obtain_count INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	sharing_at INTEGER NOT NULL DEFAULT 0,
	UNIQUE(owner_user_id, shape, livery_index)
);
CREATE INDEX IF NOT EXISTS idx_liveries_owner ON liveries(owner_user_id);
CREATE INDEX IF NOT EXISTS idx_liveries_shape_uid ON liveries(shape, uid);
CREATE INDEX IF NOT EXISTS idx_liveries_shared_updated ON liveries(is_shared, updated_at DESC);
CREATE TABLE IF NOT EXISTS livery_obtains (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	livery_uid TEXT NOT NULL,
	user_id INTEGER NOT NULL,
	obtained INTEGER NOT NULL DEFAULT 1,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	UNIQUE(livery_uid, user_id)
);
CREATE INDEX IF NOT EXISTS idx_livery_obtains_user ON livery_obtains(user_id, obtained);
CREATE TABLE IF NOT EXISTS livery_likes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	livery_uid TEXT NOT NULL,
	user_id INTEGER NOT NULL,
	liked INTEGER NOT NULL DEFAULT 1,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	UNIQUE(livery_uid, user_id)
);
CREATE INDEX IF NOT EXISTS idx_livery_likes_user ON livery_likes(user_id, liked);
CREATE TABLE IF NOT EXISTS stickers (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	uid TEXT NOT NULL UNIQUE,
	owner_user_id INTEGER NOT NULL,
	string_id TEXT NOT NULL DEFAULT '',
	sticker_dlc INTEGER NOT NULL DEFAULT 0,
	name TEXT NOT NULL,
	data_path TEXT NOT NULL,
	thumbnail_path TEXT NOT NULL,
	texture_path TEXT NOT NULL,
	download_token TEXT NOT NULL,
	is_shared INTEGER NOT NULL DEFAULT 0,
	like_count INTEGER NOT NULL DEFAULT 0,
	obtain_count INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	sharing_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_stickers_owner ON stickers(owner_user_id);
CREATE INDEX IF NOT EXISTS idx_stickers_shared_updated ON stickers(is_shared, updated_at DESC);
`
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, err
	}
	addColumn(db, "ranking_scores", "filter_data_0", "INTEGER NOT NULL DEFAULT 0")
	addColumn(db, "daily_challenges", "team", "INTEGER NOT NULL DEFAULT 0")
	addColumn(db, "daily_challenges", "team_category", "INTEGER NOT NULL DEFAULT 0")
	addColumn(db, "daily_challenge_player_states", "try_in_progress", "INTEGER NOT NULL DEFAULT 0")
	addColumn(db, "daily_challenge_player_states", "current_special_idx", "INTEGER NOT NULL DEFAULT 0")
	addColumn(db, "daily_challenge_score_submissions", "try_number", "INTEGER NOT NULL DEFAULT 0")
	if err := seedDefaultDailyChallenges(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := ensureDailyChallengeSlots(db); err != nil {
		_ = db.Close()
		return nil, err
	}

	return db, nil
}

func addColumn(db *sql.DB, table, column, def string) {
	var count int
	if err := db.QueryRow(`SELECT COUNT(1) FROM pragma_table_info(?) WHERE name = ?`, table, column).Scan(&count); err != nil || count > 0 {
		return
	}
	db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + def)
}
