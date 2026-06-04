package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

var errRedisNil = errors.New("redis: nil")

type redisClient struct {
	addr     string
	password string
	db       int
	timeout  time.Duration
}

func newRedisClient(addr, password string, db int, timeout time.Duration) *redisClient {
	if strings.TrimSpace(addr) == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = defaultRedisTimeout
	}
	return &redisClient{addr: addr, password: password, db: db, timeout: timeout}
}

func (r *redisClient) Ping() error {
	_, err := r.do("PING")
	return err
}

func (r *redisClient) Set(key, value string) error {
	_, err := r.do("SET", key, value)
	return err
}

func (r *redisClient) Get(key string) (string, error) {
	reply, err := r.do("GET", key)
	if err != nil {
		return "", err
	}
	if reply == nil {
		return "", errRedisNil
	}
	text, ok := reply.(string)
	if !ok {
		return "", fmt.Errorf("redis GET unexpected reply %T", reply)
	}
	return text, nil
}

func (r *redisClient) Del(keys ...string) (int64, error) {
	args := make([]string, 0, len(keys)+1)
	args = append(args, "DEL")
	args = append(args, keys...)
	reply, err := r.do(args...)
	if err != nil {
		return 0, err
	}
	return reply.(int64), nil
}

func (r *redisClient) HSet(key string, values map[string]string) (int64, error) {
	args := []string{"HSET", key}
	for field, value := range values {
		args = append(args, field, value)
	}
	reply, err := r.do(args...)
	if err != nil {
		return 0, err
	}
	return reply.(int64), nil
}

func (r *redisClient) HGetAll(key string) (map[string]string, error) {
	reply, err := r.do("HGETALL", key)
	if err != nil {
		return nil, err
	}
	arr, ok := reply.([]interface{})
	if !ok {
		return nil, fmt.Errorf("redis HGETALL unexpected reply %T", reply)
	}
	out := make(map[string]string, len(arr)/2)
	for i := 0; i+1 < len(arr); i += 2 {
		field, _ := arr[i].(string)
		value, _ := arr[i+1].(string)
		out[field] = value
	}
	return out, nil
}

func (r *redisClient) IncrBy(key string, delta int64) (int64, error) {
	reply, err := r.do("INCRBY", key, strconv.FormatInt(delta, 10))
	if err != nil {
		return 0, err
	}
	return reply.(int64), nil
}

func (r *redisClient) Expire(key string, ttl time.Duration) (bool, error) {
	reply, err := r.do("EXPIRE", key, strconv.FormatInt(int64(ttl.Seconds()), 10))
	if err != nil {
		return false, err
	}
	return reply.(int64) == 1, nil
}

func (r *redisClient) do(args ...string) (interface{}, error) {
	// 这里先采用短连接实现，优先保证本地部署简单和行为可控。
	conn, err := net.DialTimeout("tcp", r.addr, r.timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(r.timeout)); err != nil {
		return nil, err
	}

	reader := bufio.NewReader(conn)
	if r.password != "" {
		if err := writeRedisCommand(conn, "AUTH", r.password); err != nil {
			return nil, err
		}
		if _, err := readRedisReply(reader); err != nil {
			return nil, err
		}
	}
	if r.db > 0 {
		if err := writeRedisCommand(conn, "SELECT", strconv.Itoa(r.db)); err != nil {
			return nil, err
		}
		if _, err := readRedisReply(reader); err != nil {
			return nil, err
		}
	}

	if err := writeRedisCommand(conn, args...); err != nil {
		return nil, err
	}
	return readRedisReply(reader)
}

func writeRedisCommand(conn net.Conn, args ...string) error {
	var builder strings.Builder
	builder.WriteString("*")
	builder.WriteString(strconv.Itoa(len(args)))
	builder.WriteString("\r\n")
	for _, arg := range args {
		builder.WriteString("$")
		builder.WriteString(strconv.Itoa(len(arg)))
		builder.WriteString("\r\n")
		builder.WriteString(arg)
		builder.WriteString("\r\n")
	}
	_, err := conn.Write([]byte(builder.String()))
	return err
}

func readRedisReply(reader *bufio.Reader) (interface{}, error) {
	prefix, err := reader.ReadByte()
	if err != nil {
		return nil, err
	}
	line, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(line, "\r\n")

	switch prefix {
	case '+':
		return line, nil
	case ':':
		return strconv.ParseInt(line, 10, 64)
	case '-':
		return nil, errors.New(line)
	case '$':
		length, err := strconv.Atoi(line)
		if err != nil {
			return nil, err
		}
		if length < 0 {
			return nil, nil
		}
		buf := make([]byte, length+2)
		if _, err := io.ReadFull(reader, buf); err != nil {
			return nil, err
		}
		return string(buf[:length]), nil
	case '*':
		length, err := strconv.Atoi(line)
		if err != nil {
			return nil, err
		}
		if length < 0 {
			return nil, nil
		}
		items := make([]interface{}, 0, length)
		for i := 0; i < length; i++ {
			item, err := readRedisReply(reader)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, nil
	default:
		return nil, fmt.Errorf("unknown redis reply prefix %q", prefix)
	}
}

