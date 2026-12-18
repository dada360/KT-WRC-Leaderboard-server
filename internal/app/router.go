package app

import (
	"log"

	"github.com/gin-gonic/gin"
	"wrclushu/internal/infra"
)

func newRouter(srv *server) *gin.Engine {
	whitelistFile := infra.ResolveProjectPath(infra.GetEnv("IP_WHITELIST_FILE", defaultWhitelist))
	router := gin.New()
	router.Use(requestLogMiddleware(), gin.Recovery(), hostGuard(), userAgentGuard(), apiMethodGuard(), ipWhitelistGuard(srv, whitelistFile))

	adminGroup := router.Group("/admin")
	adminGroup.Use(requireAdminAccess(srv.adminAllow))
	adminGroup.GET("/ip-whitelist", srv.handleAdminWhitelistPage)
	adminGroup.POST("/ip-whitelist", srv.handleAdminWhitelistCreate)
	adminGroup.POST("/ip-whitelist/:id/status", srv.handleAdminWhitelistStatusUpdate)
	adminGroup.GET("/daily-challenges", srv.handleAdminDailyChallengesPage)
	adminGroup.POST("/daily-challenges", srv.handleAdminDailyChallengeCreate)
	adminGroup.POST("/daily-challenges/:uid", srv.handleAdminDailyChallengeUpdate)
	adminGroup.POST("/daily-challenges/:uid/delete", srv.handleAdminDailyChallengeDelete)
	adminGroup.GET("/rotation", srv.handleAdminRotationPage)
	adminGroup.POST("/rotation/settings", srv.handleAdminRotationSettingsUpdate)
	adminGroup.POST("/rotation/reroll", srv.handleAdminRotationReroll)
	adminGroup.GET("/liveries", srv.handleAdminLiveriesPage)
	adminGroup.GET("/liveries/:id/thumb", srv.handleAdminLiveryThumb)
	adminGroup.POST("/liveries", srv.handleAdminLiveryCreate)
	adminGroup.POST("/liveries/:id", srv.handleAdminLiveryUpdate)
	adminGroup.POST("/liveries/:id/delete", srv.handleAdminLiveryDelete)

	router.POST("/wrc11/prod/users/login", srv.handleLogin)
	router.POST("/wrc11/prod/users/getUsersNickname", srv.handleGetUsersNickname)
	router.POST("/wrc11/prod/users/retrieveUserData", srv.handleRetrieveUserData)
	router.POST("/wrc11/prod/users/getPlayerCustomization", srv.handleGetPlayerCustomization)
	router.POST("/wrc11/prod/users/updatePlayerCustomization", srv.handleUpdatePlayerCustomization)
	router.POST("/wrc11/prod/news/getActiveNews", srv.handleGetActiveNews)
	router.POST("/wrc11/prod/social/getPlayer", srv.handleGetPlayer)
	router.POST("/wrc11/prod/social/getAnotherPlayerDriverCard", srv.handleGetAnotherPlayerDriverCard)
	router.POST("/wrc11/prod/multiplayer/connect", srv.handleMultiplayerConnect)
	router.POST("/wrc11/prod/challenges/getAllChallenges", srv.handleGetAllChallenges)
	router.POST("/wrc11/prod/challenges/canPlayerTry", srv.handleCanPlayerTry)
	router.POST("/wrc11/prod/challenges/startPlayerTry", srv.handleStartPlayerTry)
	router.POST("/wrc11/prod/challenges/startSpecial", srv.handleStartSpecial)
	router.POST("/wrc11/prod/challenges/finishSpecialNotice", srv.handleFinishSpecialNotice)
	router.POST("/wrc11/prod/challenges/endPlayerTry", srv.handleEndPlayerTry)
	router.POST("/wrc11/prod/leagues/getSeasonInfos", srv.handleGetSeasonInfos)
	router.POST("/wrc11/prod/leagues/getGlobalInformations", srv.handleGetGlobalInformations)
	router.POST("/wrc11/prod/leagues/getGroupsIdsByLevel", srv.handleGetGroupsIDsByLevel)
	router.POST("/wrc11/prod/leagues/getPeriodInformations", srv.handleGetPeriodInformations)
	router.POST("/wrc11/prod/leagues/GetTriesSpecialsScores", srv.handleGetTriesSpecialsScores)
	router.POST("/wrc11/prod/leagues/getHistoricalRewards", srv.handleGetHistoricalRewards)
	router.POST("/wrc11/prod/leagues/getLastPeriodsPlayerHistory", srv.handleGetLastPeriodsPlayerHistory)
	router.POST("/wrc11/prod/leagues/getPlayersHallOfFame", srv.handleGetPlayersHallOfFame)
	router.POST("/wrc11/prod/teams/getPlayersTeamName", srv.handleGetPlayersTeamName)
	router.POST("/wrc11/prod/ranking/scoreIsBetter", srv.handleScoreIsBetter)
	router.POST("/wrc11/prod/ranking/scorePost", srv.handleScorePost)
	router.POST("/wrc11/prod/ranking/scoreGet", srv.handleScoreGet)
	router.POST("/wrc11/prod/liveries/uploadLivery", srv.handleUploadLivery)
	router.POST("/wrc11/prod/liveries/uploadLiveryPart", srv.handleUploadLiveryPart)
	router.POST("/wrc11/prod/liveries/getMyLiveries", srv.handleGetMyLiveries)
	router.POST("/wrc11/prod/liveries/downloadLivery", srv.handleDownloadLivery)
	router.POST("/wrc11/prod/liveries/downloadLiveryEditionData", srv.handleDownloadLiveryEditionData)
	router.POST("/wrc11/prod/liveries/renameLivery", srv.handleRenameLivery)
	router.POST("/wrc11/prod/liveries/deleteLivery", srv.handleDeleteLivery)
	router.POST("/wrc11/prod/liveries/duplicateLivery", srv.handleDuplicateLivery)
	router.POST("/wrc11/prod/liveries/catalog/getLiveries", srv.handleGetLiveries)
	router.POST("/wrc11/prod/liveries/catalog/share", srv.handleShareLivery)
	router.POST("/wrc11/prod/liveries/catalog/obtain", srv.handleObtainLivery)
	router.POST("/wrc11/prod/liveries/catalog/like", srv.handleLikeLivery)
	router.POST("/wrc11/prod/liveries/catalog/steal", srv.handleStealLivery)
	router.POST("/wrc11/prod/liveries/catalog/getVitrine", srv.handleGetLiveryVitrine)
	router.POST("/wrc11/prod/liveries/getNextAvailableStorageIndex", srv.handleGetNextAvailableStorageIndex)
	router.POST("/wrc11/prod/stickers/catalog/get", srv.handleGetStickersCatalog)
	router.POST("/wrc11/prod/stickers/upload", srv.handleUploadSticker)
	router.POST("/v1/analytics", srv.handleAnalytics)
	router.GET("/liveries/:uid/data", srv.handleDownloadLiveryData)
	router.GET("/liveries/:uid/thumbnail.png", srv.handleDownloadLiveryThumbnail)
	router.GET("/liveries/:uid/texture", srv.handleDownloadLiveryTexture)
	// 客户端 LAN/多人大厅会检查 download_path_texture 是否包含 "LiveryEditor/"，
	// 返回的 URL 统一带该前缀；这里注册对应下载路由，旧路由保留兼容。
	router.GET("/LiveryEditor/liveries/:uid/data", srv.handleDownloadLiveryData)
	router.GET("/LiveryEditor/liveries/:uid/thumbnail.png", srv.handleDownloadLiveryThumbnail)
	router.GET("/LiveryEditor/liveries/:uid/texture", srv.handleDownloadLiveryTexture)
	router.GET("/stickers/:uid/data", srv.handleDownloadStickerData)
	router.GET("/stickers/:uid/thumbnail.png", srv.handleDownloadStickerThumbnail)
	router.GET("/stickers/:uid/texture", srv.handleDownloadStickerTexture)
	router.GET("/download/car-state/:userID", srv.handleDownloadCarState)
	router.GET("/wrc11/prod/attachments/:table/:name", srv.handleAttachmentDownload)
	router.NoRoute(handleNoRoute)
	router.NoMethod(handleNoRoute)
	for _, route := range router.Routes() {
		log.Printf("route bound method=%s path=%s handler=%s", route.Method, route.Path, route.Handler)
	}
	return router
}

// requireAdminAccess 限制管理面板来源：本机回环 + ADMIN_ALLOW 指定的 IP/CIDR。
// 只看 TCP 来源（RemoteAddr），不信任 X-Forwarded-For，避免伪造头绕过。
func requireAdminAccess(allow adminAccessList) gin.HandlerFunc {
	return func(c *gin.Context) {
		clientIP, err := extractClientIP(c.Request.RemoteAddr)
		if err != nil || !allow.allowed(clientIP) {
			c.AbortWithStatusJSON(403, apiResponse{Status: 403, StatusText: "FORBIDDEN", Msg: "管理面板只允许本机或白名单 IP 访问", Date: nowUnix(), Data: gin.H{}})
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}
