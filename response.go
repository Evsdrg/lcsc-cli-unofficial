package main

import (
	"errors"
	"fmt"
	"io"
)

var errBodyTooLarge = errors.New("响应超过大小上限")

func readResponseBody(r io.Reader, limit int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("读取响应: %w", err)
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("%w（%d 字节）", errBodyTooLarge, limit)
	}
	return body, nil
}
