package app

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type whitelistRuleInput struct {
	RuleText string `form:"rule_text" json:"rule_text"`
	Note     string `form:"note" json:"note"`
}

func (s *server) handleAdminWhitelistPage(c *gin.Context) {
	rules, err := listWhitelistRulesForAdmin(s.db)
	if err != nil {
		s.writeError(c, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if wantsJSON(c) {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: gin.H{"rules": rules}})
		return
	}
	renderHTMLTemplate(c, adminWhitelistPage, adminWhitelistPageData{Rules: rules, Message: strings.TrimSpace(c.Query("message"))})
}

func (s *server) handleAdminWhitelistCreate(c *gin.Context) {
	var input whitelistRuleInput
	if err := c.ShouldBind(&input); err != nil {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", err.Error())
		return
	}
	input.RuleText = strings.TrimSpace(input.RuleText)
	input.Note = strings.TrimSpace(input.Note)
	if input.RuleText == "" {
		s.writeError(c, http.StatusBadRequest, "INVALID_INPUT", "rule_text missing")
		return
	}

	item, err := addWhitelistRule(s.db, s.redis, input.RuleText, input.Note)
	if err != nil {
		s.writeError(c, http.StatusConflict, "CREATE_FAILED", err.Error())
		return
	}
	if s.whitelist != nil {
		if err := s.whitelist.Reload(s.db, s.redis); err != nil {
			s.writeError(c, http.StatusInternalServerError, "WHITELIST_RELOAD_FAILED", err.Error())
			return
		}
	}

	if wantsJSON(c) {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: item})
		return
	}
	c.Redirect(http.StatusSeeOther, "/admin/ip-whitelist?message=白名单规则已添加")
}

func (s *server) handleAdminWhitelistStatusUpdate(c *gin.Context) {
	ruleID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || ruleID <= 0 {
		s.writeError(c, http.StatusBadRequest, "INVALID_ID", "invalid rule id")
		return
	}
	newStatus := strings.TrimSpace(c.PostForm("status"))
	if newStatus == "" {
		newStatus = strings.TrimSpace(c.Query("status"))
	}
	if err := updateWhitelistRuleStatus(s.db, s.redis, s.whitelist, ruleID, newStatus); err != nil {
		s.writeError(c, http.StatusConflict, "UPDATE_FAILED", err.Error())
		return
	}
	if wantsJSON(c) {
		c.JSON(http.StatusOK, apiResponse{Status: 0, StatusText: "OK", Date: nowUnix(), Data: gin.H{"updated": true}})
		return
	}
	c.Redirect(http.StatusSeeOther, "/admin/ip-whitelist?message=白名单状态已更新")
}
