//go:build unit

package repository

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	_ "github.com/Wei-Shaw/sub2api/ent/runtime"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/stretchr/testify/require"
)

// 账号列表状态筛选的回归测试：单值语义保持不变，逗号多值按 OR 命中，
// 分页 count、分页列表与 ListAllWithFilters 使用同一份筛选条件。
// 占位符编号统一归一化成 $，软删除条件统一在外层 AND，只比对条件结构。

// 各状态的单条件片段（与历史实现等价），软删除条件由 expectedStatusWhere 统一拼接。
const (
	accountStatusActiveMember        = `("accounts"."status" = $ AND "accounts"."schedulable" AND ("accounts"."rate_limit_reset_at" IS NULL OR "accounts"."rate_limit_reset_at" <= $) AND ("accounts"."temp_unschedulable_until" IS NULL OR "accounts"."temp_unschedulable_until" <= NOW()))`
	accountStatusRateLimitedMember   = `("accounts"."status" = $ AND "accounts"."rate_limit_reset_at" > $ AND ("accounts"."temp_unschedulable_until" IS NULL OR "accounts"."temp_unschedulable_until" <= NOW()))`
	accountStatusTempMember          = `("accounts"."status" = $ AND ((NOT ("accounts"."temp_unschedulable_until" IS NULL)) AND "accounts"."temp_unschedulable_until" > NOW()))`
	accountStatusUnschedulableMember = `("accounts"."status" = $ AND NOT "accounts"."schedulable" AND ("accounts"."rate_limit_reset_at" IS NULL OR "accounts"."rate_limit_reset_at" <= $) AND ("accounts"."temp_unschedulable_until" IS NULL OR "accounts"."temp_unschedulable_until" <= NOW()))`
	accountStatusPlainMember         = `"accounts"."status" = $`
	accountStatusSoftDelete          = `"accounts"."deleted_at" IS NULL`
)

func expectedStatusWhere(members ...string) string {
	if len(members) == 0 {
		return accountStatusSoftDelete
	}
	if len(members) == 1 {
		return members[0] + ` AND ` + accountStatusSoftDelete
	}
	return `(` + strings.Join(members, ` OR `) + `) AND ` + accountStatusSoftDelete
}

func TestAccountListStatusFilterSingleValueKeepsLegacySQL(t *testing.T) {
	cases := []struct {
		status string
		want   string
	}{
		{status: "active", want: expectedStatusWhere(accountStatusActiveMember)},
		{status: "rate_limited", want: expectedStatusWhere(accountStatusRateLimitedMember)},
		{status: "temp_unschedulable", want: expectedStatusWhere(accountStatusTempMember)},
		{status: "unschedulable", want: expectedStatusWhere(accountStatusUnschedulableMember)},
		{status: "inactive", want: expectedStatusWhere(accountStatusPlainMember)},
		{status: "error", want: expectedStatusWhere(accountStatusPlainMember)},
		{status: "", want: expectedStatusWhere()},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("status=%q", tc.status), func(t *testing.T) {
			got := accountListStatusWhere(t, tc.status)
			require.Equal(t, tc.want, got.countWhere)
			require.Equal(t, tc.want, got.pageWhere, "分页查询必须与 count 使用同一筛选条件")
		})
	}
}

func TestAccountListStatusFilterDefaultThreeStatusesMatchAnyOfThem(t *testing.T) {
	// 前端默认勾选：正常 / 限流中 / 临时不可调度。
	got := accountListStatusWhere(t, "active,rate_limited,temp_unschedulable")
	require.Equal(t, got.countWhere, got.pageWhere)
	require.Equal(t,
		expectedStatusWhere(accountStatusActiveMember, accountStatusRateLimitedMember, accountStatusTempMember),
		got.countWhere)

	// 时间语义保持不变，临时不可调度（窗口未过期）优先于限流：
	// 正常/限流要求临时窗口已过期；限流用 rate_limit_reset_at > now，正常用 <= now。
	require.Contains(t, got.countWhere, `"accounts"."temp_unschedulable_until" <= NOW()`)
	require.Contains(t, got.countWhere, `"accounts"."temp_unschedulable_until" > NOW()`)
	require.Contains(t, got.countWhere, `"accounts"."rate_limit_reset_at" > $`)
	require.Contains(t, got.countWhere, `"accounts"."rate_limit_reset_at" <= $`)
	// 所有分支都以 status = active 为前提：停用/异常账号不会混入默认筛选结果。
	require.Equal(t, 3, strings.Count(got.countWhere, `"accounts"."status" = $`))
}

func TestAccountListStatusFilterAnyCombinationAndOrdering(t *testing.T) {
	cases := []struct {
		status string
		want   string
	}{
		{
			status: "rate_limited,active",
			want:   expectedStatusWhere(accountStatusRateLimitedMember, accountStatusActiveMember),
		},
		{
			status: "temp_unschedulable,unschedulable,error",
			want:   expectedStatusWhere(accountStatusTempMember, accountStatusUnschedulableMember, accountStatusPlainMember),
		},
		{
			// 允许前端带空格和尾逗号。
			status: " rate_limited , temp_unschedulable ,",
			want:   expectedStatusWhere(accountStatusRateLimitedMember, accountStatusTempMember),
		},
		{
			// 只有空值时等价于不传 status。
			status: ",",
			want:   expectedStatusWhere(),
		},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("status=%q", tc.status), func(t *testing.T) {
			got := accountListStatusWhere(t, tc.status)
			require.Equal(t, tc.want, got.countWhere)
			require.Equal(t, tc.want, got.pageWhere)
		})
	}
}

func TestAccountListStatusFilterListAllSharesSameWhere(t *testing.T) {
	status := "active,rate_limited,temp_unschedulable"
	listed := accountListStatusWhere(t, status)
	all := accountListStatusWhereAll(t, status)
	require.Equal(t, listed.countWhere, all.allWhere, "ListAllWithFilters 复用同一筛选条件")
}

type statusFilterQueryCapture struct {
	countWhere string
	pageWhere  string
	allWhere   string
}

// accountListStatusWhere 用 sqlmock 捕获 ListWithFilters 实际下发的 count 与分页 SQL。
func accountListStatusWhere(t *testing.T, status string) statusFilterQueryCapture {
	t.Helper()
	capture, mock := newStatusFilterCapture(t)
	mock.ExpectQuery("count").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery("page").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	_, _, err := capture.repo.ListWithFilters(context.Background(), pagination.PaginationParams{Page: 1, PageSize: 20}, "", "", status, "", 0, "")
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
	var out statusFilterQueryCapture
	for _, query := range capture.queries {
		if strings.Contains(normalizeSQLWhitespace(query), "COUNT(") {
			out.countWhere = statusFilterWhere(query)
		} else {
			out.pageWhere = statusFilterWhere(query)
		}
	}
	return out
}

// accountListStatusWhereAll 只捕获 ListAllWithFilters 的查询条件。
func accountListStatusWhereAll(t *testing.T, status string) statusFilterQueryCapture {
	t.Helper()
	capture, mock := newStatusFilterCapture(t)
	mock.ExpectQuery("page").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	_, err := capture.repo.ListAllWithFilters(context.Background(), "", "", status, "", 0, "")
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
	var out statusFilterQueryCapture
	require.Len(t, capture.queries, 1)
	out.allWhere = statusFilterWhere(capture.queries[0])
	return out
}

type statusFilterCapture struct {
	repo    *accountRepository
	queries []string
}

func newStatusFilterCapture(t *testing.T) (*statusFilterCapture, sqlmock.Sqlmock) {
	t.Helper()
	capture := &statusFilterCapture{}
	matcher := sqlmock.QueryMatcherFunc(func(expected, actual string) error {
		capture.queries = append(capture.queries, actual)
		isCount := strings.Contains(actual, "COUNT(")
		if (expected == "count") != isCount {
			return fmt.Errorf("查询类型不符: %s", actual)
		}
		return nil
	})
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(matcher))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	t.Cleanup(func() { _ = client.Close() })
	capture.repo = newAccountRepositoryWithSQL(client, db, nil)
	return capture, mock
}

// statusFilterWhere 归一化占位符并截取 WHERE 片段（去掉 ORDER BY / LIMIT）。
func statusFilterWhere(query string) string {
	normalized := normalizeSQLWhitespace(query)
	where := normalized[strings.Index(normalized, " WHERE ")+len(" WHERE "):]
	for _, cut := range []string{" ORDER BY ", " LIMIT "} {
		if i := strings.Index(where, cut); i >= 0 {
			where = where[:i]
		}
	}
	return regexp.MustCompile(`\$\d+`).ReplaceAllString(where, "$")
}
