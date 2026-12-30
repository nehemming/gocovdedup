package half

import "testing"

func TestHalf(t *testing.T) {
	for range 3 {
		if got := Half(8); got != 4 {
			t.Errorf("got %d", got)
		}
	}
}
