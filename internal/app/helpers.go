package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func randomHex(size int) string {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%d", time.Now().UnixNano())))
		return hex.EncodeToString(sum[:])
	}
	return hex.EncodeToString(buf)
}

func readRawBody(c *gin.Context) (string, error) {
	body, err := c.GetRawData()
	if err != nil {
		return "", err
	}
	raw := strings.TrimSpace(string(body))
	if raw == "" {
		return "", errors.New("empty request body")
	}
	return raw, nil
}

func decodeJWTPayload(rawJWT string, out interface{}) error {
	parts := strings.Split(rawJWT, ".")
	if len(parts) != 3 {
		return fmt.Errorf("expected jwt with 3 sections, got %d", len(parts))
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}
	if err := json.Unmarshal(payloadBytes, out); err != nil {
		return fmt.Errorf("parse payload json: %w", err)
	}
	return nil
}

func anyString(value interface{}) string {
	if value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(typed)
	}
}

func parseQueryInt(c *gin.Context, key string, fallback int) int {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

func nowUnix() int64 {
	return time.Now().Unix()
}

func currentSeasonWindowUTC() (time.Time, time.Time) {
	now := time.Now().UTC()
	return now.Add(-48 * time.Hour), now.Add(48 * time.Hour)
}

func formatUTC(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func parseBoardName(boardName string) (boardNameParts, error) {
	boardName = strings.ToLower(strings.TrimSpace(boardName))
	if !strings.HasPrefix(boardName, "rally") {
		return boardNameParts{}, errors.New("invalid board_name prefix")
	}
	index := strings.LastIndex(boardName, "_")
	if index <= len("rally") || index == len(boardName)-1 {
		return boardNameParts{}, errors.New("invalid board_name format")
	}
	parts := boardNameParts{
		BoardName:   boardName,
		BoardPrefix: boardName[:index],
		ClassCode:   boardName[index+1:],
	}
	if _, ok := validBoardPrefixes[parts.BoardPrefix]; !ok {
		return boardNameParts{}, errors.New("unsupported board_name prefix")
	}
	if _, ok := allowedClassCodes[parts.ClassCode]; !ok {
		return boardNameParts{}, errors.New("unsupported class code")
	}
	return parts, nil
}
