/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"anytime/consts"
	"errors"
	"fmt"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
	"os"
	"reflect"
	"strconv"
)

//	{
//	"resource_code":   {0, "资源编码"},
//	"sn":              {1, "序列号"},
//	"status":          {6, "物理状态"},
//	"user":            {7, "使用人"},
//	"useDepartment":   {8, "使用部门"},
//	"useEnv":          {10, "使用环境"},
//	"contract":        {15, "合同编号"},
//	"renewalContract": {16, "续保合同号"},
//}

type Rule struct {
	Description string `json:"description"`
	Expression  string `json:"expression"`
	Index       int    `json:"index"`
}

func (rule *Rule) Validate() error {
	if rule.Expression == "" {
		return errors.New("expression cannot be empty")
	}
	return nil
}

// rulesCmd represents the rules command
var rulesCmd = &cobra.Command{
	Use:   "rules",
	Short: "rmis检测规则的增删改查",
	Long:  `rmis check规则的编辑更改`,
	Run: func(cmd *cobra.Command, args []string) {
		table := tablewriter.NewWriter(os.Stdout)
		table.SetHeader([]string{"中文名称", "英文名称", "列号"})

		fmt.Println("*************字段定义**************")
		typ := reflect.TypeOf(consts.RmisFullRow{})
		num := typ.NumField()
		for i := 0; i < num; i++ {
			if i == num-1 {
				continue
			}
			field := typ.Field(i)
			table.Append([]string{field.Name, field.Tag.Get("dc"), strconv.Itoa(i + 1)})
		}

		table.Render()
		fmt.Println("*************************规则定义***********************")
		table2 := tablewriter.NewWriter(os.Stdout)

		table2.SetHeader([]string{"规则名称", "规则公式"})
		for _, rule := range Expressions {
			table2.Append([]string{rule.Description, rule.Expression})
		}
		table2.Render()
		fmt.Println("************可用函数*************")
		table3 := tablewriter.NewWriter(os.Stdout)
		table2.SetHeader([]string{"函数名称", "作用"})
		table3.Append([]string{"strlen", "返回字符串或数组的长度"})
		table3.Append([]string{"month", "返回两个字符串差的月份数"})
		table3.Append([]string{"contains", "返回字符串是否包含某个字符串"})
		table3.Render()
	},
}

func init() {
	rmisCmd.AddCommand(rulesCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	// rulesCmd.PersistentFlags().String("foo", "", "A help for foo")

	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// rulesCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}
