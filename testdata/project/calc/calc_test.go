package calc

import "testing"

func TestDivide(t *testing.T) {
	if got, err := Divide(6, 3); got != 2 || err != nil {
		t.Errorf("got %d, %v", got, err)
	}
}
