package app

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

// rankingGhostTopN 表示普通排行榜每张榜最多保留前 N 名玩家的回放文件。
// 客户端排行榜默认每页 10 条，第 11 名以后不会再主动拉取回放。
const rankingGhostTopN = 10

// rankingGhostTopUsers 返回某张普通排行榜当前前 N 名的 user_id 集合。
// 排序口径必须与 scoreGet/listRankingRows 完全一致，否则会出现
// 「榜上靠前但无回放」或「榜外却还留着回放」。
func (s *server) rankingGhostTopUsers(boardName string, n int) (map[string]bool, error) {
	if n <= 0 {
		n = rankingGhostTopN
	}
	rows, err := s.db.Query(`
SELECT user_id FROM ranking_scores
WHERE board_name = ?
ORDER BY score ASC, updated_at ASC, user_id ASC
LIMIT ?
`, boardName, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keep := make(map[string]bool, n)
	for rows.Next() {
		var userID string
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		keep[userID] = true
	}
	return keep, rows.Err()
}

// pruneRankingGhosts 删除某张普通排行榜里不在前 N 名集合中的 .attach 文件。
// 只清理 .attach，不碰写入过程中的 .ghost-*.tmp。
func (s *server) pruneRankingGhosts(boardName string, keep map[string]bool) {
	if s == nil || strings.TrimSpace(s.ghostDir) == "" || !validGhostTableName(boardName) {
		return
	}
	dir := filepath.Join(s.ghostDir, boardName)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".attach") {
			continue
		}
		userID := strings.TrimSuffix(name, ".attach")
		if keep[userID] {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err == nil {
			removed++
		}
	}
	if removed > 0 {
		log.Printf("[ghost] pruned %d ranking attachment(s) board=%s", removed, boardName)
	}
}

// pruneRankingGhostsTopN 重新计算某张榜的前 N 名并清理被挤出去的回放。
func (s *server) pruneRankingGhostsTopN(boardName string) {
	keep, err := s.rankingGhostTopUsers(boardName, rankingGhostTopN)
	if err != nil {
		log.Printf("[ghost] prune ranking ghosts failed board=%s err=%v", boardName, err)
		return
	}
	s.pruneRankingGhosts(boardName, keep)
}

// pruneAllRankingGhosts 启动时扫一遍 ghosts/ 下的普通排行榜目录，
// 清理历史遗留的超额回放。日赛目录（01/02 等数字）不在处理范围。
func (s *server) pruneAllRankingGhosts() {
	if s == nil || strings.TrimSpace(s.ghostDir) == "" {
		return
	}
	entries, err := os.ReadDir(s.ghostDir)
	if err != nil {
		return
	}
	prunedBoards := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if _, err := parseBoardName(name); err != nil {
			continue
		}
		s.pruneRankingGhostsTopN(name)
		prunedBoards++
	}
	if prunedBoards > 0 {
		log.Printf("[ghost] checked top-%d limit for %d ranking board(s)", rankingGhostTopN, prunedBoards)
	}
}
