package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 使用独立连接，不调用会迁移表或重建存储引用的应用 DB()。
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	userID := flag.String("user", "", "项目所属账号 ID")
	projectID := flag.String("project", "", "待回填项目 ID")
	database := flag.String("database", "", "必须匹配的数据库名")
	schema := flag.String("schema", "", "必须匹配的 schema 名")
	apply := flag.Bool("apply", false, "执行回填；默认只输出 dry-run 报告")
	maintenance := flag.Bool("maintenance-confirmed", false, "已停写并完成一致备份")
	flag.Parse()
	if strings.TrimSpace(*userID) == "" || strings.TrimSpace(*projectID) == "" ||
		*database == "" || *schema == "" {
		return fmt.Errorf("必须指定 user、project、database 和 schema")
	}
	if *apply && !*maintenance {
		return fmt.Errorf("执行回填前必须停写、备份并指定 maintenance-confirmed")
	}
	dsn := strings.TrimSpace(os.Getenv("CANVAS_BACKFILL_DATABASE_DSN"))
	if dsn == "" {
		return fmt.Errorf("必须显式提供 CANVAS_BACKFILL_DATABASE_DSN")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return fmt.Errorf("回填数据库连接失败")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("回填数据库连接不可用")
	}
	defer sqlDB.Close()
	var actualDatabase, actualSchema string
	if err := db.Raw("SELECT current_database(), current_schema()").Row().
		Scan(&actualDatabase, &actualSchema); err != nil {
		return fmt.Errorf("数据库身份检查失败")
	}
	if actualDatabase != *database || actualSchema != *schema {
		return fmt.Errorf("实际数据库或 schema 与声明不一致，拒绝执行")
	}
	ctx := service.WithUser(context.Background(), model.AuthUser{ID: *userID, Role: model.UserRoleUser})
	report, err := service.BackfillCurrentUserCanvasGraph(ctx, db, *projectID, !*apply)
	if err != nil {
		return fmt.Errorf("回填读取或事务失败；未提交任何更改，请核对隔离连接和表结构")
	}
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		return err
	}
	if len(report.Issues) > 0 {
		return fmt.Errorf("回填校验未通过，详见报告，未写入目标关系表")
	}
	return nil
}
