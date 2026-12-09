package main

import (
	"regexp"
	"strconv"
	"strings"
)

// reCcode 匹配立创 C 编号（C + 数字）。
var reCcode = regexp.MustCompile(`^[Cc][0-9]+$`)

// normalizeCode 去掉首尾空白并转大写。
func normalizeCode(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func itoa(i int) string     { return strconv.Itoa(i) }
func itoa64(i int64) string { return strconv.FormatInt(i, 10) }
func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
