//go:build !linux

package main

import "errors"

func burn([]Request, Shape) ([]int64, error) {
	return nil, errors.New("burn needs Linux: other systems have no CPU quota to test")
}
