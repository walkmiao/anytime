package main

import (
	"fmt"
	"time"

	"github.com/PaesslerAG/gval"
)

type User struct {
	Date1  string
	Date2  string
	Months string
}

func main() {
	u := User{
		Date1:  "20240102",
		Date2:  "20260102",
		Months: "24",
	}
	para := map[string]any{
		"user": u,
	}
	var strlen = gval.Function("strlen", func(args ...interface{}) (interface{}, error) {
		length := len(args[0].(string))
		return (float64)(length), nil
	})
	var months = func(a, b interface{}) (interface{}, error) {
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
	}
	value, err := gval.Evaluate("strlen(user.Date1)>0&&strlen(user.Date2)&&month(user.Date1,user.Date2)==user.Months",
		para,
		// define Date comparison because it is not part expression language gval
		gval.Function("month", months), strlen,
	)
	if err != nil {
		fmt.Println(err)
	}

	fmt.Print(value)

}
