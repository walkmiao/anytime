package cmd

import (
	"fmt"
	"github.com/PaesslerAG/gval"
	"strings"
	"time"
)

type FUNC = string

const (
	Month    = "month"
	StrLen   = "strlen"
	Contains = "contains"
)

var months = gval.Function(Month, func(a, b interface{}) (interface{}, error) {
	date1, ok1 := a.(string)
	date2, ok2 := b.(string)

	if ok1 && ok2 {
		t1, err := time.Parse("20060102", date1)
		if err != nil {
			return nil, err
		}
		t2, err := time.Parse("20060102", date2)
		if err != nil {
			return nil, err
		}
		return int(t2.Sub(t1).Hours() / 24 / 30), nil
	}
	return nil, fmt.Errorf("unexpected operands types (%T) > (%T)", a, b)
})

var strlen = gval.Function(StrLen, func(args ...interface{}) (interface{}, error) {
	length := len(args[0].(string))
	return (float64)(length), nil
})
var contains = gval.Function(Contains, func(args ...interface{}) (interface{}, error) {
	str := args[0].(string)
	sub := args[1].(string)
	return strings.Contains(str, sub), nil
})
