// Package half uses the other package, so its tests run code of both.
package half

import "example.com/project/calc"

// Half divides by two.
func Half(n int) int {
	half, _ := calc.Divide(n, 2)

	return half
}
