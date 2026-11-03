package service

import "testing"

func TestShouldLogVideoPoll(t *testing.T) {
	for _, test := range []struct { status string; httpStatus int; want bool }{
		{status: "processing", httpStatus: 200, want: false},
		{status: "queued", httpStatus: 200, want: false},
		{status: "completed", httpStatus: 200, want: true},
		{status: "failed", httpStatus: 200, want: true},
		{status: "processing", httpStatus: 502, want: true},
		{status: "processing", httpStatus: 0, want: true},
	} {
		if got := ShouldLogVideoPoll(test.status, test.httpStatus); got != test.want {
			t.Errorf("ShouldLogVideoPoll(%q, %d) = %t, want %t", test.status, test.httpStatus, got, test.want)
		}
	}
}
