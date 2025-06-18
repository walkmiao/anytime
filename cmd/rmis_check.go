/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"anytime/consts"
	"context"
	"encoding/json"
	"fmt"
	"github.com/PaesslerAG/gval"
	"github.com/expr-lang/expr"
	"github.com/spf13/cobra"
	"github.com/tealeg/xlsx/v3"
	"io"
	"log"
	"log/slog"
	"os"
	"strings"
	"time"
)

var Expressions []Rule

var exprEnvs = expr.Env(map[string]interface{}{
	"isEmpty": func(v interface{}) bool {
		return v == nil || v == ""

	}})
var exprRules = map[string]Rule{}
var errorRow []consts.RmisFullRow
var Para = map[string]any{}

var head consts.RmisFullRow

// rmisCheckCmd represents the rmisCheck command
var rmisCheckCmd = &cobra.Command{
	Use:   "checker",
	Short: "检测RMIS全量清单的规则",
	Long:  `检测RMIS全量清单规则`,
	Run: func(cmd *cobra.Command, args []string) {
		log.Printf("准备同步本地的rmis检测规则....\n")
		fs, err := os.OpenFile("rules.json", os.O_RDONLY|os.O_CREATE, 0600)
		if err != nil {
			panic(err)
		}
		defer fs.Close()
		data, err := io.ReadAll(fs)
		if err != nil {
			panic(err)
		}

		if len(data) > 0 {
			if err = json.Unmarshal(data, &Expressions); err != nil {
				panic(err)
			}
		}
		log.Printf("同步本地规则成功,共%d条规则！\n", len(Expressions))
		h := slog.NewTextHandler(os.Stdout, nil)
		h.Enabled(context.Background(), slog.LevelDebug)
		logger := slog.New(h)
		if len(Expressions) <= 0 {
			logger.Error("暂时还未录入规则,即将退出...")
			return
		}
		filePath, err := cmd.Flags().GetString("file")
		if err != nil {
			logger.Error("打开rmis全量表格错误", "error", err)
			return
		}
		if filePath == "" {
			logger.Error("rmis全量表格的path未指定")
			return
		}
		ruleStrs, err := cmd.Flags().GetStringSlice("rule")
		if err != nil {
			logger.Error("获取检测规则索引错误", "error", err)
			return
		}

		if len(ruleStrs) == 0 {
			for _, rule := range Expressions {
				exprRules[rule.Expression] = rule
			}

		} else {
			logger.Info("指定规则如下", "rule", ruleStrs)
			for _, str := range ruleStrs {
				for _, rule := range Expressions {
					if strings.Contains(rule.Expression, str) {
						_, ok := exprRules[rule.Expression]
						if ok {
							continue
						}
						logger.Info("命中规则", "规则", rule.Expression, "描述", rule.Description)
						exprRules[rule.Expression] = rule
					}
				}
			}

		}
		f, err := xlsx.OpenFile(filePath)
		if err != nil {
			panic(err)
		}
		sheet := f.Sheets[0]
		err = sheet.ForEachRow(visitor)
		if err != nil {
			logger.Error("遍历excel发生错误:%v", err)
			return
		}
		logger.Info("检测结束", "总行数", sheet.MaxRow-1, "出错行数", len(errorRow))
		newf := xlsx.NewFile()
		newSheet, err := newf.AddSheet("Sheet1")
		if err != nil {
			logger.Error("新建sheet错误", "error", err)
			return
		}
		newSheet.AddRow().WriteStruct(&head, -1)
		for _, item := range errorRow {
			r := newSheet.AddRow()
			ip := &item
			r.WriteStruct(ip, -1)
		}
		fname := fmt.Sprintf("rmis检测出错记录-%s.xlsx", time.Now().Format("20060102-150405"))
		err = newf.Save(fname)
		if err != nil {
			logger.Error("保存检测出错记录错误", "error", err)
			return
		}
		logger.Info("保存检测结果成功, 已记录到文件", "文件名", fname)
	},
}

func visitor(r *xlsx.Row) error {

	var item consts.RmisFullRow
	if err := r.ReadStruct(&item); err != nil {
		return err
	}
	if r.GetCoordinate() == 0 {
		head = item
		return nil
	}
	Para["row"] = item
	for _, exp := range exprRules {
		v, err := gval.Evaluate(exp.Expression, Para, strlen, months, contains)
		if err != nil {
			return err
		}
		//规则检测到不符合
		//1.v是error的情况
		err, ok := v.(error)
		if ok {
			if err != nil {
				item.ErrorCode = err.Error()
				errorRow = append(errorRow, item)
			}
		} else {
			result, ok := v.(bool)
			if ok && !result {
				item.ErrorCode = exp.Description
				errorRow = append(errorRow, item)
			}
		}
	}
	return nil
}

func init() {
	rmisCmd.AddCommand(rmisCheckCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	rmisCheckCmd.PersistentFlags().StringP("file", "f", "rmis全量.xlsx", "rmis全量的表格")
	rmisCheckCmd.PersistentFlags().StringSliceP("rule", "r", []string{}, "rmis检测的规则如果不设定则默认应用所有规则")

	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// rmisCheckCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}
