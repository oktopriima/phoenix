package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/spf13/viper"
	"github.com/subosito/gotenv"
)

type AppConfig struct {
	App struct {
		Name string `mapstructure:"name"`
		Port string `mapstructure:"port"`
		// Env is "production", "staging" or "local". Debug details are only returned outside production.
		Env string `mapstructure:"env"`
	} `mapstructure:"app"`
	HTTP struct {
		// CorsOrigins is a comma-separated list of allowed origins; empty allows every origin.
		CorsOrigins string `mapstructure:"cors_origins"`
		// BodyLimit caps the request body, e.g. "2M".
		BodyLimit string `mapstructure:"body_limit"`
	} `mapstructure:"http"`
	Database struct {
		// Server is "mysql" or "postgres".
		Server          string `mapstructure:"server"`
		MaxOpenConns    int    `mapstructure:"max_open_conns"`
		MaxIdleConns    int    `mapstructure:"max_idle_conns"`
		ConnMaxLifetime int    `mapstructure:"conn_max_lifetime"` // seconds
	} `mapstructure:"database"`
	Mysql struct {
		Host     string `mapstructure:"host"`
		Port     string `mapstructure:"port"`
		Database string `mapstructure:"database"`
		User     string `mapstructure:"user"`
		Password string `mapstructure:"password"`
	} `mapstructure:"mysql"`
	Postgres struct {
		Host     string `mapstructure:"host"`
		Port     string `mapstructure:"port"`
		Database string `mapstructure:"database"`
		User     string `mapstructure:"user"`
		Password string `mapstructure:"password"`
		SSLMode  string `mapstructure:"sslmode"`
	} `mapstructure:"postgres"`
	Redis struct {
		// Address is host:port. Leave it empty to run without Redis.
		Address  string `mapstructure:"address"`
		Password string `mapstructure:"password"`
		Database int    `mapstructure:"database"`
		PoolSize int    `mapstructure:"pool_size"`
	} `mapstructure:"redis"`
	Jwt struct {
		Key      string `mapstructure:"key"`
		Issuer   string `mapstructure:"issuer"`
		Audience string `mapstructure:"audience"`
		Duration int64  `mapstructure:"duration"` // seconds
	} `mapstructure:"jwt"`
	Encryption struct {
		// Key encrypts and decrypts values with pkg/encryption. Every service that reads the
		// same values must use the same key. Optional: only needed when something uses it.
		Key string `mapstructure:"key"`
	} `mapstructure:"encryption"`
	Log struct {
		Directory string `mapstructure:"directory"`
		File      string `mapstructure:"file"`
		Http      string `mapstructure:"http"`
		Sql       string `mapstructure:"sql"`
		// SqlQueries logs every SQL statement when true; otherwise only slow queries and errors.
		SqlQueries bool `mapstructure:"sql_queries"`
	} `mapstructure:"log"`
}

// IsProduction reports whether APP_ENV is "production".
func (c AppConfig) IsProduction() bool {
	return strings.EqualFold(c.App.Env, "production")
}

// NewAppConfig loads configuration from a dotenv file and the process
// environment. Real environment variables take precedence over the file.
//
// Each struct field maps to an upper-cased, underscore-joined variable,
// e.g. app.port -> APP_PORT, jwt.duration -> JWT_DURATION.
//
// The file is CONFIG_PATH/.env by default, or CONFIG_PATH/.env.<OS_ENV>
// when OS_ENV is set. A missing file is not an error, so the app can run
// purely on environment variables (e.g. in containers).
func NewAppConfig() (AppConfig, error) {
	var app AppConfig

	file := ".env"
	if osEnv := os.Getenv("OS_ENV"); osEnv != "" {
		file = ".env." + osEnv
	}
	file = filepath.Join(os.Getenv("CONFIG_PATH"), file)

	// gotenv.Load does not override variables that are already set.
	if err := gotenv.Load(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return app, err
	}

	v := viper.New()
	v.SetEnvKeyReplacer(strings.NewReplacer(`.`, `_`))
	v.AutomaticEnv()
	setDefaults(v)
	bindEnvs(v, reflect.TypeOf(app), "")

	if err := v.Unmarshal(&app); err != nil {
		return app, err
	}
	return app, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("app.name", "phoenix")
	v.SetDefault("app.port", "8000")
	v.SetDefault("app.env", "local")
	v.SetDefault("http.body_limit", "2M")
	v.SetDefault("database.server", "mysql")
	v.SetDefault("database.max_open_conns", 25)
	v.SetDefault("database.max_idle_conns", 10)
	v.SetDefault("database.conn_max_lifetime", 300)
	v.SetDefault("postgres.sslmode", "disable")
	v.SetDefault("redis.pool_size", 10)
	v.SetDefault("jwt.duration", 3600)
	v.SetDefault("log.directory", "log")
	v.SetDefault("log.file", "app.log")
	v.SetDefault("log.http", "http.log")
	v.SetDefault("log.sql", "sql.log")
}

// bindEnvs registers every mapstructure key of t with viper so Unmarshal
// picks them up from the environment; AutomaticEnv alone only works for Get.
func bindEnvs(v *viper.Viper, t reflect.Type, prefix string) {
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		key := field.Tag.Get("mapstructure")
		if key == "" {
			continue
		}
		if prefix != "" {
			key = prefix + "." + key
		}

		if field.Type.Kind() == reflect.Struct {
			bindEnvs(v, field.Type, key)
			continue
		}
		_ = v.BindEnv(key)
	}
}
