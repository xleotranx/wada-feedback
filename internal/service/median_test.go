package service

import "testing"

func TestMedianSeconds(t *testing.T) {
	cases := []struct {
		name string
		in   []int64
		want float64
	}{
		{"empty", nil, 0},
		{"odd unsorted", []int64{10, 2, 4}, 4},
		{"even", []int64{3, 1}, 2},
		{"even unsorted", []int64{4, 1, 3, 2}, 2.5},
		{"single", []int64{7}, 7},
	}
	for _, tc := range cases {
		if got := medianSeconds(tc.in); got != tc.want {
			t.Fatalf("%s: medianSeconds(%v) = %v, want %v", tc.name, tc.in, got, tc.want)
		}
	}
}
