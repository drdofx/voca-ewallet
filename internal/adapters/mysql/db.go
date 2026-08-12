package mysql

import (
	"context"
	"database/sql"
	"time"

	"github.com/drdofx/voca-ewallet/internal/platform/config"
	drivermysql "github.com/go-sql-driver/mysql"
)

type DBTX interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func NewDB(ctx context.Context, cfg config.Config) (*sql.DB, error) {
	driverConfig, err := drivermysql.ParseDSN(cfg.DatabaseDSN)
	if err != nil {
		return nil, err
	}
	driverConfig.ParseTime = true
	driverConfig.Loc = time.UTC

	db, err := sql.Open("mysql", driverConfig.FormatDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(cfg.DatabaseMaxOpen)
	db.SetMaxIdleConns(cfg.DatabaseMaxIdle)
	db.SetConnMaxLifetime(cfg.DatabaseConnMaxLifetime)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}
