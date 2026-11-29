package main

import "testing"

func TestVersionSatisfies(t *testing.T) {
	tests := []struct {
		version    string
		constraint string
		want       bool
	}{
		// 基础
		{"1.2.3", "*", true},
		{"1.2.3", "", true},
		{"1.2.3", "1.2.3", true},
		{"1.2.3", "1.2.4", false},
		// 单操作符
		{"1.2.3", ">=1.0.0", true},
		{"1.2.3", ">=2.0.0", false},
		{"1.2.3", "<=1.2.3", true},
		{"1.2.3", ">1.2.3", false},
		{"1.2.3", "<2.0.0", true},
		// ^ 和 ~
		{"1.5.0", "^1.2.0", true},
		{"2.0.0", "^1.2.0", false},
		{"1.2.9", "~1.2.0", true},
		{"1.3.0", "~1.2.0", false},
		// 组合（空格 = 与）
		{"1.5.0", ">=1.0.0 <2.0.0", true},
		{"2.5.0", ">=1.0.0 <2.0.0", false},
		{"0.5.0", ">=1.0.0 <2.0.0", false},
		{"1.0.0", ">=1.0.0 <2.0.0", true},
		{"1.999.999", ">=1.0.0 <2.0.0", true},
		// 或
		{"1.5.0", ">=1.0.0 <2.0.0 || >=3.0.0", true},
		{"3.5.0", ">=1.0.0 <2.0.0 || >=3.0.0", true},
		{"2.5.0", ">=1.0.0 <2.0.0 || >=3.0.0", false},
		// 三条件与
		{"1.5.0", ">=1.0.0 <2.0.0 !=1.9.9", true},
		{"1.9.9", ">=1.0.0 <2.0.0 !=1.9.9", false},
	}
	for _, tt := range tests {
		got := versionSatisfies(tt.version, tt.constraint)
		if got != tt.want {
			t.Errorf("versionSatisfies(%q, %q) = %v，期望 %v",
				tt.version, tt.constraint, got, tt.want)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.0.0", "1.0.1", -1},
		{"1.0.1", "1.0.0", 1},
		{"1.10.0", "1.9.0", 1},
		{"2.0.0", "10.0.0", -1},
		{"v1.0.0", "1.0.0", 0},
		{"1.0.0-beta", "1.0.0", 0},
	}
	for _, tt := range tests {
		got := compareVersions(tt.a, tt.b)
		if got != tt.want {
			t.Errorf("compareVersions(%q, %q) = %d，期望 %d", tt.a, tt.b, got, tt.want)
		}
	}
}
