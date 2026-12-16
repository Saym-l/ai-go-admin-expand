package jobs

import (
	"context"
	"math"
	"strings"
	"testing"
)

func TestParseKeepDays(t *testing.T) {
	cases := []struct {
		name        string
		params      map[string]any
		defaultDays int
		want        int
		wantErr     bool
	}{
		{"nil params uses default", nil, 30, 30, false},
		{"missing key uses default", map[string]any{}, 90, 90, false},
		{"valid integer", map[string]any{"keep_days": float64(7)}, 30, 7, false},
		{"lower bound", map[string]any{"keep_days": float64(1)}, 30, 1, false},
		{"upper bound", map[string]any{"keep_days": float64(36500)}, 30, 36500, false},
		{"zero rejected", map[string]any{"keep_days": float64(0)}, 30, 0, true},
		{"negative rejected", map[string]any{"keep_days": float64(-1)}, 30, 0, true},
		{"fraction rejected", map[string]any{"keep_days": 1.5}, 30, 0, true},
		{"too large rejected", map[string]any{"keep_days": float64(36501)}, 30, 0, true},
		{"NaN rejected", map[string]any{"keep_days": math.NaN()}, 30, 0, true},
		{"Inf rejected", map[string]any{"keep_days": math.Inf(1)}, 30, 0, true},
		{"wrong type rejected", map[string]any{"keep_days": "30"}, 30, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseKeepDays(tc.params, tc.defaultDays)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("期望报错，实际返回 %d", got)
				}
				if !strings.Contains(err.Error(), "keep_days") {
					t.Fatalf("错误信息应包含 keep_days: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("意外错误: %v", err)
			}
			if got != tc.want {
				t.Fatalf("parseKeepDays = %d, 期望 %d", got, tc.want)
			}
		})
	}
}

func TestLogCleanInvalidParamsFailFast(t *testing.T) {
	ctx := context.Background()
	invalid := map[string]any{"keep_days": float64(0)}
	for name, handler := range map[string]func(context.Context, map[string]any) error{
		"crontabLogClean": crontabLogClean,
		"adminLogClean":   adminLogClean,
		"loginLogClean":   loginLogClean,
	} {
		t.Run(name, func(t *testing.T) {
			if err := handler(ctx, invalid); err == nil {
				t.Fatal("非法 keep_days 应在访问数据库前直接报错")
			}
		})
	}
}
