package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr string

	DBDSN string

	JWTSecret string

	CookieName     string
	CookieSecure   bool
	CookieSameSite string

	FrontendOrigin string
	ExtraOrigins   []string

	UploadDir string
}

func Load() Config {
	cfg := Config{
		Addr:           getenv("APP_ADDR", ":8080"),
		DBDSN:          getenv("DB_DSN", "wrc:wrcpass@tcp(127.0.0.1:3306)/word_random_check?charset=utf8mb4&parseTime=True&loc=Local"),
		JWTSecret:      getenv("JWT_SECRET", "dev-secret-change-me"),
		CookieName:     getenv("COOKIE_NAME", "wrc_session"),
		CookieSecure:   getenvBool("COOKIE_SECURE", false),
		CookieSameSite: getenv("COOKIE_SAMESITE", "Lax"),
		FrontendOrigin: getenv("FRONTEND_ORIGIN", "http://localhost:3000"),
		ExtraOrigins:   parseOrigins(os.Getenv("EXTRA_ORIGINS")),
		UploadDir:      getenv("UPLOAD_DIR", "./data/uploads"),
	}
	return cfg
}

func parseOrigins(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	for _, o := range strings.Split(s, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			out = append(out, o)
		}
	}
	return out
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getenvBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

