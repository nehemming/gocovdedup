// Package calc is code to measure.
package calc

import "errors"

// ErrZero is returned for a division by zero.
var ErrZero = errors.New("division by zero")

// Divide has a branch that no test runs.
func Divide(a, b int) (int, error) {
	if b == 0 {
		return 0, ErrZero
	}

	return a / b, nil
}

// Unused is never run.
func Unused() int { return 1 }
