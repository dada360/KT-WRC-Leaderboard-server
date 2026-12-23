// wrcg-hashpw 生成管理后台密码的 bcrypt 哈希：
//
//	go run ./tools/hashpw -password '你的密码'
//	go run ./tools/hashpw              # 从标准输入读取一行（避免密码进 shell 历史）
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	password := flag.String("password", "", "管理员密码；留空则从标准输入读取一行")
	flag.Parse()

	pw := *password
	if pw == "" {
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		pw = strings.TrimRight(line, "\r\n")
	}
	if pw == "" {
		fmt.Fprintln(os.Stderr, "密码不能为空")
		os.Exit(1)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		fmt.Fprintf(os.Stderr, "生成哈希失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(hash))
}
