package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// 聚合分组的「线路路由」存取：pp_video_line_routes（迁移 228；237/238 增加短视频单独切换）。
// 调用方（管理端路由 / 视频提交）负责鉴权与名字校验；这里只做存取。

func (r *usageBillingRepository) ListPPVideoLineRoutes(ctx context.Context, groupID int64) (map[string]string, error) {
	if r == nil || r.db == nil {
		return nil, sql.ErrConnDone
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT line_name, target_line_name FROM pp_video_line_routes WHERE group_id = $1`, groupID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	routes := make(map[string]string)
	for rows.Next() {
		var line, target string
		if err := rows.Scan(&line, &target); err != nil {
			return nil, err
		}
		routes[line] = target
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return routes, nil
}

func (r *usageBillingRepository) SetPPVideoLineRoute(ctx context.Context, groupID int64, lineName, targetLineName string) error {
	if r == nil || r.db == nil {
		return sql.ErrConnDone
	}
	// $2 and $3 are only ever compared / stored as text; the casts keep PostgreSQL from having to
	// infer a type for a parameter that appears twice (the 2026-11 submit incident).
	// A route saved without a short rule serves every request: replacing a route that had one
	// through this method must not leave the old short rule behind.
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO pp_video_line_routes (group_id, line_name, target_line_name)
		VALUES ($1, $2::text, $3::text)
		ON CONFLICT (group_id, line_name)
		DO UPDATE SET target_line_name = EXCLUDED.target_line_name,
		              short_target_line_name = NULL,
		              max_duration_seconds = NULL,
		              updated_at = NOW()
	`, groupID, strings.TrimSpace(lineName), strings.TrimSpace(targetLineName))
	return err
}

// ListPPVideoLineRouteShortRules returns the short rule of every route of a group: line name -> rule,
// the zero rule for a route without one (every row of the group is listed, so a reader sees the
// rule of the same row it sees the target of).
func (r *usageBillingRepository) ListPPVideoLineRouteShortRules(ctx context.Context, groupID int64) (map[string]service.PPVideoLineRouteShortRule, error) {
	if r == nil || r.db == nil {
		return nil, sql.ErrConnDone
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT line_name, COALESCE(short_target_line_name, ''), COALESCE(max_duration_seconds, 0)
		FROM pp_video_line_routes WHERE group_id = $1`, groupID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	rules := make(map[string]service.PPVideoLineRouteShortRule)
	for rows.Next() {
		var line string
		var rule service.PPVideoLineRouteShortRule
		if err := rows.Scan(&line, &rule.TargetLineName, &rule.MaxSeconds); err != nil {
			return nil, err
		}
		rules[line] = rule
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return rules, nil
}

// SetPPVideoLineRouteWithShortRule creates or replaces a route together with its short rule in one
// statement (the zero rule = none), so a short target can never be stored without its length limit.
// targetLineName equals lineName when the line is not switched as a whole.
func (r *usageBillingRepository) SetPPVideoLineRouteWithShortRule(ctx context.Context, groupID int64, lineName, targetLineName string, rule service.PPVideoLineRouteShortRule) error {
	if r == nil || r.db == nil {
		return sql.ErrConnDone
	}
	// $4 / $5 are stored as NULL when empty / 0; the casts follow SetPPVideoLineRoute.
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO pp_video_line_routes (group_id, line_name, target_line_name, short_target_line_name, max_duration_seconds)
		VALUES ($1, $2::text, $3::text, NULLIF($4::text, ''), NULLIF($5::int, 0))
		ON CONFLICT (group_id, line_name)
		DO UPDATE SET target_line_name = EXCLUDED.target_line_name,
		              short_target_line_name = EXCLUDED.short_target_line_name,
		              max_duration_seconds = EXCLUDED.max_duration_seconds,
		              updated_at = NOW()
	`, groupID, strings.TrimSpace(lineName), strings.TrimSpace(targetLineName),
		strings.TrimSpace(rule.TargetLineName), rule.MaxSeconds)
	return err
}

func (r *usageBillingRepository) DeletePPVideoLineRoute(ctx context.Context, groupID int64, lineName string) error {
	if r == nil || r.db == nil {
		return sql.ErrConnDone
	}
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM pp_video_line_routes WHERE group_id = $1 AND line_name = $2::text`,
		groupID, strings.TrimSpace(lineName))
	return err
}

func (r *usageBillingRepository) GetPPVideoLineRouteGroupPlatform(ctx context.Context, groupID int64) (string, error) {
	if r == nil || r.db == nil {
		return "", sql.ErrConnDone
	}
	var platform string
	err := r.db.QueryRowContext(ctx,
		`SELECT platform FROM groups WHERE id = $1 AND deleted_at IS NULL`, groupID).Scan(&platform)
	if errors.Is(err, sql.ErrNoRows) {
		return "", service.ErrPPVideoLineRouteGroupNotFound
	}
	if err != nil {
		return "", err
	}
	return platform, nil
}

// ppVideoLineRoutesSwitchKey is the row of the settings table that holds the global switch of line
// routes ("true" = on). The row is absent until an operator first turns the switch on.
const ppVideoLineRoutesSwitchKey = "pp_video_line_routes_enabled"

func (r *usageBillingRepository) GetPPVideoLineRoutesEnabled(ctx context.Context) (bool, error) {
	if r == nil || r.db == nil {
		return false, sql.ErrConnDone
	}
	var value string
	err := r.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = $1::text`, ppVideoLineRoutesSwitchKey).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(value), "true"), nil
}

func (r *usageBillingRepository) SetPPVideoLineRoutesEnabled(ctx context.Context, enabled bool) error {
	if r == nil || r.db == nil {
		return sql.ErrConnDone
	}
	value := "false"
	if enabled {
		value = "true"
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO settings (key, value, updated_at)
		VALUES ($1::text, $2::text, NOW())
		ON CONFLICT (key)
		DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()
	`, ppVideoLineRoutesSwitchKey, value)
	return err
}
