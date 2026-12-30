package main

import (
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Settings struct {
	Provider  string
	BaseURL   string
	APIKey    string
	ModelName string
	Timeout   time.Duration
}

// loadSettings 只读工作目录中的可选 .env，不把文件内容写入进程环境。
func loadSettings() (Settings, error) {
	file, err := godotenv.Read(".env")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		// 解析错误可能包含带密钥的原文。
		return Settings{}, errors.New("cannot read or parse .env")
	}
	value := func(key, fallback string) string {
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		if v, ok := file[key]; ok {
			return v
		}
		return fallback
	}

	settings := Settings{
		Provider:  value("MODEL_PROVIDER", "mock"),
		BaseURL:   strings.TrimSpace(value("MODEL_BASE_URL", "")),
		APIKey:    strings.TrimSpace(value("MODEL_API_KEY", "")),
		ModelName: value("MODEL_NAME", "mock-1"),
	}
	seconds, err := strconv.ParseFloat(value("MODEL_TIMEOUT_SECONDS", "30"), 64)
	// 转换前检查纳秒范围，避免正小数被截成零或超过 time.Duration 上限。
	ns := seconds * float64(time.Second)
	if err != nil || math.IsNaN(ns) || ns < 1 || ns >= math.MaxInt64 {
		return Settings{}, errors.New("MODEL_TIMEOUT_SECONDS must be a positive duration in seconds")
	}
	settings.Timeout = time.Duration(ns)
	if err := settings.validate(); err != nil {
		return Settings{}, err
	}
	return settings, nil
}

// 从环境加载和在 Go 中直接构造的配置使用同一组校验规则。
func (s Settings) validate() error {
	switch s.Provider {
	case "mock":
		// 本地模拟无需地址和密钥。
	case "openai_compatible":
		if strings.TrimSpace(s.BaseURL) == "" {
			return errors.New("MODEL_BASE_URL is required for openai_compatible")
		}
		if strings.TrimSpace(s.APIKey) == "" {
			return errors.New("MODEL_API_KEY is required for openai_compatible")
		}
	default:
		return errors.New("MODEL_PROVIDER must be mock or openai_compatible")
	}
	if s.Timeout <= 0 {
		return errors.New("MODEL_TIMEOUT_SECONDS must be a positive duration in seconds")
	}
	return nil
}
