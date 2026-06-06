package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	App       AppConfig
	HTTP      HTTPConfig
	Postgres  PostgresConfig
	Redis     RedisConfig
	Security  SecurityConfig
	RateLimit RateLimitConfig
	CORS      CORSConfig
	Game      GameConfig
	Uploads   UploadsConfig
	TLS       TLSConfig
	FX        FXConfig
}

type AppConfig struct {
	Env              string
	Name             string
	PublicBaseURL    string
	FrontendBaseURL  string
	FrontendDistDir  string // path al directorio dist del frontend para SPA fallback
}

type HTTPConfig struct {
	Port         int
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

type PostgresConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	DB       string
	SSLMode  string
	MaxConns int
	MinConns int
}

func (p PostgresConfig) DSN() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=%s",
		p.User, p.Password, p.Host, p.Port, p.DB, p.SSLMode,
	)
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

type SecurityConfig struct {
	JWTAccessSecret  []byte
	JWTRefreshSecret []byte
	JWTAccessTTL     time.Duration
	JWTRefreshTTL    time.Duration
	BcryptCost       int
	Argon2Time       uint32
	Argon2Memory     uint32
	Argon2Threads    uint8
	Argon2KeyLen     uint32
	CSRFSecret       []byte
	PasswordPepper   []byte
}

type RateLimitConfig struct {
	RPS              float64
	Burst            int
	LoginPerMinute   int
}

type CORSConfig struct {
	AllowedOrigins []string
}

type GameConfig struct {
	MinPlayers              int
	MaxPlayers              int
	MinPlayersForTwoImpost  int
	MinImpostors            int
	MaxImpostors            int
	BetMinUSD               float64
	BetMaxUSD               float64
	HouseFeePercent         float64
}

type UploadsConfig struct {
	Dir                string
	MaxAvatarMB        int
	MaxCategoryImageMB int
}

type TLSConfig struct {
	Enabled  bool
	CertFile string
	KeyFile  string
}

type FXConfig struct {
	Provider string
	APIKey   string
	CacheTTL time.Duration
}

func Load(path string) (*Config, error) {
	if path != "" {
		_ = godotenv.Load(path)
	} else {
		_ = godotenv.Load()
	}

	c := &Config{
		App: AppConfig{
			Env:             getEnv("APP_ENV", "development"),
			Name:            getEnv("APP_NAME", "juego-impostor"),
			PublicBaseURL:   getEnv("PUBLIC_BASE_URL", "http://localhost:8080"),
			FrontendBaseURL: getEnv("FRONTEND_BASE_URL", "http://localhost:3000"),
			FrontendDistDir: getEnv("FRONTEND_DIST_DIR", ""),
		},
		HTTP: HTTPConfig{
			Port:         getInt("HTTP_PORT", 8080),
			ReadTimeout:  getDuration("HTTP_READ_TIMEOUT", 15*time.Second),
			WriteTimeout: getDuration("HTTP_WRITE_TIMEOUT", 15*time.Second),
			IdleTimeout:  getDuration("HTTP_IDLE_TIMEOUT", 60*time.Second),
		},
		Postgres: PostgresConfig{
			Host:     getEnv("POSTGRES_HOST", "localhost"),
			Port:     getInt("POSTGRES_PORT", 5432),
			User:     mustEnv("POSTGRES_USER"),
			Password: mustEnv("POSTGRES_PASSWORD"),
			DB:       mustEnv("POSTGRES_DB"),
			SSLMode:  getEnv("POSTGRES_SSLMODE", "disable"),
			MaxConns: getInt("POSTGRES_MAX_CONNS", 20),
			MinConns: getInt("POSTGRES_MIN_CONNS", 2),
		},
		Redis: RedisConfig{
			Addr:     getEnv("REDIS_ADDR", "localhost:6379"),
			Password: getEnv("REDIS_PASSWORD", ""),
			DB:       getInt("REDIS_DB", 0),
		},
		Security: SecurityConfig{
			JWTAccessSecret:  []byte(mustEnv("JWT_ACCESS_SECRET")),
			JWTRefreshSecret: []byte(mustEnv("JWT_REFRESH_SECRET")),
			JWTAccessTTL:     getDuration("JWT_ACCESS_TTL", 15*time.Minute),
			JWTRefreshTTL:    getDuration("JWT_REFRESH_TTL", 720*time.Hour),
			BcryptCost:       getInt("BCRYPT_COST", 12),
			Argon2Time:       uint32(getInt("ARGON2_TIME", 3)),
			Argon2Memory:     uint32(getInt("ARGON2_MEMORY", 65536)),
			Argon2Threads:    uint8(getInt("ARGON2_THREADS", 4)),
			Argon2KeyLen:     uint32(getInt("ARGON2_KEYLEN", 32)),
			CSRFSecret:       []byte(mustEnv("CSRF_SECRET")),
			PasswordPepper:   []byte(mustEnv("PASSWORD_PEPPER")),
		},
		RateLimit: RateLimitConfig{
			RPS:            getFloat("RATE_LIMIT_RPS", 20),
			Burst:          getInt("RATE_LIMIT_BURST", 40),
			LoginPerMinute: getInt("LOGIN_RATE_LIMIT_PER_MIN", 10),
		},
		CORS: CORSConfig{
			AllowedOrigins: splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "")),
		},
		Game: GameConfig{
			MinPlayers:             getInt("GAME_MIN_PLAYERS", 3),
			MaxPlayers:             getInt("GAME_MAX_PLAYERS", 25),
			MinPlayersForTwoImpost: getInt("GAME_MIN_PLAYERS_FOR_TWO_IMPOSTORS", 6),
			MinImpostors:           getInt("GAME_MIN_IMPOSTORS", 1),
			MaxImpostors:           getInt("GAME_MAX_IMPOSTORS", 2),
			BetMinUSD:              getFloat("BET_MIN_USD", 10),
			BetMaxUSD:              getFloat("BET_MAX_USD", 1000),
			HouseFeePercent:        getFloat("HOUSE_FEE_PERCENT", 10),
		},
		Uploads: UploadsConfig{
			Dir:                getEnv("UPLOADS_DIR", "./uploads"),
			MaxAvatarMB:        getInt("MAX_AVATAR_SIZE_MB", 2),
			MaxCategoryImageMB: getInt("MAX_CATEGORY_IMAGE_MB", 5),
		},
		TLS: TLSConfig{
			Enabled:  getBool("TLS_ENABLED", false),
			CertFile: getEnv("TLS_CERT_FILE", ""),
			KeyFile:  getEnv("TLS_KEY_FILE", ""),
		},
		FX: FXConfig{
			Provider: getEnv("FX_PROVIDER", "exchangerate.host"),
			APIKey:   getEnv("FX_API_KEY", ""),
			CacheTTL: getDuration("FX_CACHE_TTL", time.Hour),
		},
	}
	return c, nil
}

func getEnv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func mustEnv(k string) string {
	v := os.Getenv(k)
	if v == "" {
		panic(fmt.Sprintf("missing required env var: %s", k))
	}
	return v
}

func getInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getFloat(k string, def float64) float64 {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.ParseFloat(v, 64); err == nil {
			return n
		}
	}
	return def
}

func getBool(k string, def bool) bool {
	if v := os.Getenv(k); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func getDuration(k string, def time.Duration) time.Duration {
	if v := os.Getenv(k); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

func splitCSV(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
