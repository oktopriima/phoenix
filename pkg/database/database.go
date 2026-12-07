// Package database opens the SQL database (MySQL or Postgres) through GORM.
package database

import (
	"fmt"
	"log"
	"net/url"
	"time"

	"gitlab.com/parknparcel/phoenix/pkg/config"
	"gitlab.com/parknparcel/phoenix/pkg/logger"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormLogger "gorm.io/gorm/logger"
)

// slowQueryThreshold marks a query as slow in the SQL log.
const slowQueryThreshold = 200 * time.Millisecond

// Open connects to the database named by DATABASE_SERVER and configures its connection pool.
// It does not run any migration: the schema is owned by the database, not by this service.
func Open(cfg config.AppConfig) (*gorm.DB, error) {
	dialector, err := dialectorFor(cfg)
	if err != nil {
		return nil, err
	}

	queryLogger, err := newQueryLogger(cfg)
	if err != nil {
		return nil, err
	}

	db, err := gorm.Open(dialector, &gorm.Config{
		PrepareStmt:            true,
		SkipDefaultTransaction: true,
		Logger:                 queryLogger,
	})
	if err != nil {
		return nil, fmt.Errorf("open %s database: %w", cfg.Database.Server, err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(time.Duration(cfg.Database.ConnMaxLifetime) * time.Second)

	return db, nil
}

// Close closes the database's connection pool.
func Close(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func dialectorFor(cfg config.AppConfig) (gorm.Dialector, error) {
	switch cfg.Database.Server {
	case "mysql":
		c := cfg.Mysql
		// utf8mb4 stores every unicode character (utf8 in MySQL is 3 bytes and drops emoji).
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			c.User, c.Password, c.Host, c.Port, c.Database)
		return mysql.Open(dsn), nil
	case "postgres":
		c := cfg.Postgres
		u := url.URL{
			Scheme:   "postgres",
			User:     url.UserPassword(c.User, c.Password),
			Host:     c.Host + ":" + c.Port,
			Path:     c.Database,
			RawQuery: url.Values{"sslmode": {c.SSLMode}}.Encode(),
		}
		return postgres.Open(u.String()), nil
	default:
		return nil, fmt.Errorf("unsupported DATABASE_SERVER %q: use mysql or postgres", cfg.Database.Server)
	}
}

// newQueryLogger writes SQL to a daily file. By default only slow queries and errors are logged;
// LOG_SQL_QUERIES=true logs every statement, which helps locally but is noisy in production.
func newQueryLogger(cfg config.AppConfig) (gormLogger.Interface, error) {
	w, err := logger.NewDailyWriter(cfg.Log.Directory, cfg.Log.Sql)
	if err != nil {
		return nil, err
	}

	level := gormLogger.Warn
	if cfg.Log.SqlQueries {
		level = gormLogger.Info
	}

	return gormLogger.New(log.New(w, "", log.LstdFlags), gormLogger.Config{
		SlowThreshold:             slowQueryThreshold,
		LogLevel:                  level,
		IgnoreRecordNotFoundError: true,
		Colorful:                  false,
	}), nil
}
