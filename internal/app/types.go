package app

import (
	"database/sql"
	"sync"
	"time"
)

type server struct {
	db            *sql.DB
	redis         *redisClient
	sessions      *sessionStore
	ipAccessGuard *ipAccessGuard
	whitelist     *whitelistStore
	ghostDir      string
}

type sessionStore struct {
	mu                 sync.RWMutex
	sessions           map[string]session
	userTokens         map[int64]string
	pendingDailyScores map[string]pendingDailyScore
}

type session struct {
	UserID    int64
	Nickname  string
	PlayerKey string
	ExpiresAt time.Time
}

type pendingDailyScore struct {
	BoardName   string
	Score       int64
	FilterData0 int
	ExpiresAt   time.Time
}

type user struct {
	ID             int64
	PlatformUserID string
	Nickname       string
	PlayerKey      string
	Platform       string
}

type whitelistRule struct {
	ID        int64  `json:"id"`
	RuleText  string `json:"rule_text"`
	RuleType  string `json:"rule_type"`
	Status    string `json:"status"`
	Note      string `json:"note"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

type jwtPayload struct {
	Version                 string `json:"version"`
	Flags                   int    `json:"flags"`
	PlatformValidationToken string `json:"platform_validation_token"`
	PlatformUserID          string `json:"platform_user_id"`
	Platform                string `json:"platform"`
	Nickname                string `json:"nickname"`
	Key                     string `json:"key"`
	Token                   string `json:"token"`
	Localisation            string `json:"localisation"`
}

type apiResponse struct {
	Status     int         `json:"status"`
	StatusText string      `json:"status_text"`
	Msg        string      `json:"msg,omitempty"`
	Date       int64       `json:"date"`
	Data       interface{} `json:"data"`
}

type multiplayerConnectData struct {
	ClientID           string `json:"client_id"`
	ConnectionPassword string `json:"connection_password"`
	RoomID             int    `json:"room_id"`
}

type multiplayerConnectResponse struct {
	Status     int                    `json:"status"`
	StatusText string                 `json:"status_text"`
	Msg        string                 `json:"msg"`
	Date       int64                  `json:"date"`
	Data       multiplayerConnectData `json:"data"`
}

type scoreIsBetterRequest struct {
	Version     string `json:"version"`
	Flags       int    `json:"flags"`
	BoardName   string `json:"board_name"`
	BoardOwner  string `json:"board_owner"`
	Score       string `json:"score"`
	Token       string `json:"token"`
	FilterData0 int    `json:"filter_data_0"`
}

type scoreGetRequest struct {
	Version              string `json:"version"`
	Flags                int    `json:"flags"`
	BoardName            string `json:"board_name"`
	BoardOwner           string `json:"board_owner"`
	Offset               int    `json:"offset"`
	Limit                int    `json:"limit"`
	Token                string `json:"token"`
	Mode                 int    `json:"mode"`
	OnlyInPlatformFamily bool   `json:"only_in_platform_family"`
}

type scorePostRequest struct {
	Version     string `json:"version"`
	Flags       int    `json:"flags"`
	BoardName   string `json:"board_name"`
	BoardOwner  string `json:"board_owner"`
	Score       string `json:"score"`
	Token       string `json:"token"`
	FilterData0 int    `json:"filter_data_0"`
	Attachment  string `json:"attachment"`
}

type getPlayersTeamNameRequest struct {
	Version string   `json:"version"`
	Flags   int      `json:"flags"`
	Token   string   `json:"token"`
	Players []string `json:"players"`
}

type tokenOnlyRequest struct {
	Version string `json:"version"`
	Flags   int    `json:"flags"`
	Token   string `json:"token"`
}

type getPlayerRequest struct {
	Version             string `json:"version"`
	Flags               int    `json:"flags"`
	AvatarID            int    `json:"avatar_id"`
	BackgroundID        int    `json:"background_id"`
	TitleID             int    `json:"title_id"`
	XPValue             int    `json:"xp_value"`
	CurrentPlayerStatus int    `json:"current_player_status"`
	CurrentTeamUID      string `json:"current_team_uid"`
	CrossplayEnabled    bool   `json:"crossplay_enabled"`
	Token               string `json:"token"`
	Localisation        string `json:"localisation"`
}

type getGroupsIDsByLevelRequest struct {
	Version          string `json:"version"`
	Flags            int    `json:"flags"`
	IsTeamLeagueType bool   `json:"is_team_league_type"`
	Token            string `json:"token"`
	Localisation     string `json:"localisation"`
}

type getTriesSpecialsScoresRequest struct {
	Version      string `json:"version"`
	Flags        int    `json:"flags"`
	EventUID     string `json:"event_uid"`
	Token        string `json:"token"`
	Localisation string `json:"localisation"`
}

type retrieveUserDataRequest struct {
	Version         string `json:"version"`
	Flags           int    `json:"flags"`
	Token           string `json:"token"`
	RetrievedUserID string `json:"retrieved_user_id"`
	DataRoot        string `json:"data_root"`
}

type getPlayerCustomizationRequest struct {
	Version         string `json:"version"`
	Flags           int    `json:"flags"`
	RequestedPlayer string `json:"requested_player"`
	Token           string `json:"token"`
	Localisation    string `json:"localisation"`
}

type startPlayerTryRequest struct {
	Version      string `json:"version"`
	Flags        int    `json:"flags"`
	ChallengeUID string `json:"challenge_uid"`
	IsWarmup     bool   `json:"is_warmup"`
	Token        string `json:"token"`
	Localisation string `json:"localisation"`
}

type startSpecialRequest struct {
	Version      string `json:"version"`
	Flags        int    `json:"flags"`
	ChallengeUID string `json:"challenge_uid"`
	SpecialIdx   int    `json:"special_idx"`
	Token        string `json:"token"`
	Localisation string `json:"localisation"`
}

type endPlayerTryRequest struct {
	Version      string `json:"version"`
	Flags        int    `json:"flags"`
	ChallengeUID string `json:"challenge_uid"`
	Token        string `json:"token"`
	Localisation string `json:"localisation"`
}

type finishSpecialNoticeRequest struct {
	Version             string `json:"version"`
	Flags               int    `json:"flags"`
	AvatarID            int    `json:"avatar_id"`
	BackgroundID        int    `json:"background_id"`
	TitleID             int    `json:"title_id"`
	XPValue             int    `json:"xp_value"`
	CurrentPlayerStatus int    `json:"current_player_status"`
	CurrentTeamUID      string `json:"current_team_uid"`
	SpecialIdx          int    `json:"special_idx"`
	Score               int64  `json:"score"`
	ChallengeUID        string `json:"challenge_uid"`
	LeaderboardTableID  string `json:"leaderboard_table_id"`
	IsDNF               bool   `json:"is_dnf"`
	Token               string `json:"token"`
	Localisation        string `json:"localisation"`
}

type rankingScoreRecord struct {
	ID             int64
	BoardName      string
	UserID         string
	PlatformUserID string
	Nickname       string
	FilterData0    int
	Score          int64
	CreatedAt      int64
	UpdatedAt      int64
}

type scoreGetRow struct {
	UserID         string `json:"user_id"`
	Score          string `json:"score"`
	FilterData0    int    `json:"filter_data_0"`
	PlatformUserID string `json:"platform_user_id"`
	Platform       string `json:"platform"`
	Nickname       string `json:"nickname"`
	GenericID      any    `json:"generic_id"`
	Attachment     bool   `json:"attachment"`
	Rank           int    `json:"rank"`
}

type boardNameParts struct {
	BoardName   string
	BoardPrefix string
	ClassCode   string
}

type dailyBoardParts struct {
	ChallengeUID string
	GroupID      int
	BaseBoard    string
}

type liveryDownloadInfos struct {
	DownloadToken       string `json:"download_token"`
	DownloadPathData    string `json:"download_path_data"`
	DownloadPathThumb   string `json:"download_path_thumbnail"`
	DownloadPathTexture string `json:"download_path_texture"`
}

type liveryItem struct {
	ID            int64               `json:"id"`
	Shape         int                 `json:"shape"`
	StickerDLC    bool                `json:"sticker_dlc"`
	Name          string              `json:"name"`
	CreationDate  string              `json:"creation_date"`
	EditionDate   string              `json:"edition_date"`
	Index         int                 `json:"index"`
	Obtained      bool                `json:"obtained"`
	PartsCount    int                 `json:"parts_count"`
	DownloadInfos liveryDownloadInfos `json:"download_infos"`
	SharingDate   string              `json:"sharing_date"`
	LikeCount     int                 `json:"like_count"`
	ObtainCount   int                 `json:"obtain_count"`
	IsLiked       bool                `json:"is_liked"`
	IsObtained    bool                `json:"is_obtained"`
	IsOwn         bool                `json:"is_own"`
	IsShared      bool                `json:"is_shared"`
	PlayerIDs     []int64             `json:"player_ids"`
}

type stickerItem struct {
	ID            int64               `json:"id"`
	UID           string              `json:"uid"`
	StickerDLC    bool                `json:"sticker_dlc"`
	Name          string              `json:"name"`
	CreationDate  string              `json:"creation_date"`
	EditionDate   string              `json:"edition_date"`
	DownloadInfos liveryDownloadInfos `json:"download_infos"`
	SharingDate   string              `json:"sharing_date"`
	LikeCount     int                 `json:"like_count"`
	ObtainCount   int                 `json:"obtain_count"`
	IsLiked       bool                `json:"is_liked"`
	IsObtained    bool                `json:"is_obtained"`
	IsOwn         bool                `json:"is_own"`
	IsShared      bool                `json:"is_shared"`
	PlayerIDs     []int64             `json:"player_ids"`
}

type getLiveryVitrineRequest struct {
	Version        string `json:"version"`
	Flags          int    `json:"flags"`
	ID             int64  `json:"id"`
	CatalogVersion int    `json:"catalog_version"`
	GameVersion    string `json:"game_version"`
	Token          string `json:"token"`
	Localisation   string `json:"localisation"`
}

type obtainLiveryRequest struct {
	Version        string `json:"version"`
	Flags          int    `json:"flags"`
	ID             int64  `json:"id"`
	Obtain         bool   `json:"obtain"`
	CatalogVersion int    `json:"catalog_version"`
	GameVersion    string `json:"game_version"`
	Token          string `json:"token"`
	Localisation   string `json:"localisation"`
}

type uploadLiveryRequest struct {
	Version              string `json:"version"`
	Flags                int    `json:"flags"`
	LiveryIndex          int    `json:"livery_index"`
	LiveryShape          int    `json:"livery_shape"`
	LiveryName           string `json:"livery_name"`
	StickerDLC           bool   `json:"sticker_dlc"`
	EncodedData          string `json:"encoded_data"`
	EncodedDataThumbnail string `json:"encoded_data_thumbnail"`
	PartsCount           int    `json:"parts_count"`
	EncodedDataLivery    string `json:"encoded_data_livery"`
	CatalogVersion       int    `json:"catalog_version"`
	GameVersion          string `json:"game_version"`
	Token                string `json:"token"`
	Localisation         string `json:"localisation"`
}

type getNextAvailableStorageIndexRequest struct {
	Version        string `json:"version"`
	Flags          int    `json:"flags"`
	Token          string `json:"token"`
	LiveryShape    int    `json:"livery_shape"`
	CatalogVersion int    `json:"catalog_version"`
	GameVersion    string `json:"game_version"`
	Localisation   string `json:"localisation"`
}
