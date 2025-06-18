/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"encoding/json"
	"log"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// addCmd represents the add command
var addCmd = &cobra.Command{
	Use:   "add",
	Short: "添加rmis校验规则",
	Long:  `添加rmis校验规则，支持单个或者多个`,
	Run: func(cmd *cobra.Command, args []string) {
		if len(args) <= 0 {
			panic("add rules args must be greater than one")
		}
		addRules := make([]Rule, 0, len(args))
		for _, arg := range args {
			results := strings.Split(arg, ":")
			if len(results) != 2 {
				panic("add rules arg must be in format: 'description:expr'")
			}
			addRules = append(addRules, Rule{
				Expression:  results[1],
				Description: results[0],
			})
		}
		f, err := os.OpenFile("rules.json", os.O_RDONLY|os.O_CREATE|os.O_TRUNC, 0600)
		if err != nil {
			panic(err)
		}
		defer f.Close()
		Expressions = append(Expressions, addRules...)
		data2, err := json.Marshal(Expressions)
		if err != nil {
			panic(err)
		}
		_, err = f.Write(data2)
		if err != nil {
			panic(err)
		}
		log.Printf("添加规则%d条成功，当前共%d条规则\n", len(addRules), len(Expressions))
	},
}

func init() {
	rulesCmd.AddCommand(addCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	// addCmd.PersistentFlags().String("foo", "", "A help for foo")

	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// addCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}
