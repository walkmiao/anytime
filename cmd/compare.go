/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"errors"
	"fmt"
	"github.com/tealeg/xlsx/v3"
	"log"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type RmisRow struct {
	Row          int    `json:"row"`
	ResourceCode string `json:"resourceCode" xlsx:"0"`
	Serial       string `json:"serial" xlsx:"1"`
	BigType      string `json:"bigType" xlsx:"2"`
	SmallType    string `json:"smallType" xlsx:"3"`
	Brand        string `json:"brand" xlsx:"4"`
	Model        string `json:"model" xlsx:"5"`
	FmsCode      string `json:"fmsCode" xlsx:"51"`
	BiZhong      string `json:"biZhong" xlsx:"17"`
	Price        string `json:"price" xlsx:"18"`
}

type FmisRow struct {
	Row          int    `json:"row,omitempty"`
	FmsCode      string `json:"code,omitempty" xlsx:"0"`
	ResourceCode string `json:"resouceCode,omitempty" xlsx:"57"` //科技设备编码
	Name         string `json:"name" xlsx:"3"`                   //资产名称
	BigType      string `json:"bigType" xlsx:"4"`                //大类
	SmallType    string `json:"smallType" xlsx:"5"`              //小类
	CreateDate   string `json:"createDate" xlsx:"8"`             //建卡日期
	BrandModel   string `json:"brandModel" xlsx:"16"`            //品牌型号
	HistoryPrice string `json:"historyPrice" xlsx:"43"`          //历史成本
	Producer     string `json:"producer" xlsx:"54"`              //制造商
	Power        string `json:"power" xlsx:"55"`                 //功率
	Serial       string `json:"serial" xlsx:"56"`
}

// compareCmd represents the compare command
var compareCmd = &cobra.Command{
	Use:   "compare",
	Short: "比较RMIS和固定资产的差异",
	Long: `A longer description that spans multiple lines and likely contains examples
and usage of using your command. For example:

Cobra is a CLI library for Go that empowers applications.
This application is a tool to generate the needed files
to quickly create a Cobra application.`,
	Run: func(cmd *cobra.Command, args []string) {
		p, err := cmd.Flags().GetString("path")
		if err != nil {
			panic(err)
		}
		t, err := cmd.Flags().GetString("type")
		if err != nil {
			panic(err)
		}

		skip, _ := cmd.Flags().GetUint8("skip")

		files, err := os.ReadDir(p)
		if err != nil {
			panic(fmt.Sprintf("读取目录错误:%v", err))
		}
		var rmisPath string
		var fmisPath string
		for _, f := range files {
			if !f.IsDir() && strings.Contains(strings.ToUpper(f.Name()), "RMIS") {
				rmisPath = path.Join(p, f.Name())
				continue
			}
			if !f.IsDir() && strings.Contains(strings.ToUpper(f.Name()), "FMS-ALL") {
				fmisPath = path.Join(p, f.Name())
			}
		}
		log.Printf("发现rmis文件路径:%s fmis文件路径:%s\n", rmisPath, fmisPath)
		r1, err := readRmisSheets(rmisPath)
		if err != nil {
			panic(fmt.Sprintf("读取rmis文件:%v 发生错误:%v", rmisPath, err))
		}
		log.Printf("读取rmis文件成功!\n")
		r2, err := readFmisSheets(fmisPath)
		if err != nil {
			panic(fmt.Sprintf("读取fms文件:%v 发生错误:%v", fmisPath, err))
		}
		log.Printf("读取fms文件成功!\n")

		switch t {
		case "rmis":
			log.Printf("【RMIS】开始比较rmis中异常记录....\n")
			err = rmisDiff(r1, r2)
			if err != nil {
				panic(fmt.Sprintf("比较rmis中异常记录错误:%v", err))
			}
			log.Printf("生成rmis异常记录成功。\n")
		case "fms":
			log.Printf("【FMS】开始比较固定资产中异常记录...")
			err = fmisDiff(r1, r2, skip)
			if err != nil {
				panic(fmt.Sprintf("比较固定资产中异常记录错误:%v", err))
			}
			log.Printf("生成固定资产异常记录成功。\n")

		default:
			log.Printf("暂不支持类型:%s的比较策略", t)
		}

	},
}

func init() {
	rmisCmd.AddCommand(compareCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	// compareCmd.PersistentFlags().String("foo", "", "A help for foo")
	compareCmd.Flags().StringP("path", "p", ".", "rmis和固定资产表格的路径")
	compareCmd.Flags().StringP("type", "t", "rmis", "rmis中和fms不匹配的策略类型，目前支持[rmis,fms]")
	compareCmd.Flags().Uint8P("skip", "s", 2, "跳过检查的类，电子1机具2,其它数字不跳过")
	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// compareCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}

func readRmisSheets(p string) (result map[string]*RmisRow, err error) {
	f, err := xlsx.OpenFile(p)
	if err != nil {
		err = fmt.Errorf("读取Excel文件[%s]发生错误:%v", p, err)
		return
	}
	if len(f.Sheets) <= 0 {
		err = errors.New("excel文件没有sheet")
		return
	}
	st := f.Sheets[0]
	result = make(map[string]*RmisRow)
	err = st.ForEachRow(func(row *xlsx.Row) error {
		if row.GetCoordinate() == 0 {
			return nil
		}
		var item RmisRow
		item.Row = row.GetCoordinate() + 1
		if err = row.ReadStruct(&item); err != nil {
			return err
		}
		result[item.ResourceCode] = &item
		return nil
	}, xlsx.SkipEmptyRows)
	return
}

func readFmisSheets(p string) (result map[string]*FmisRow, err error) {
	f, err := xlsx.OpenFile(p)
	if err != nil {
		err = fmt.Errorf("读取Excel文件[%s]发生错误:%v", p, err)
		return
	}
	if len(f.Sheets) <= 0 {
		err = errors.New("excel文件没有sheet")
		return
	}
	st := f.Sheets[0]
	result = make(map[string]*FmisRow)
	err = st.ForEachRow(func(row *xlsx.Row) error {
		if row.GetCoordinate() == 0 {
			return nil
		}
		var item FmisRow
		item.Row = row.GetCoordinate() + 1
		if err = row.ReadStruct(&item); err != nil {
			return err
		}
		result[item.FmsCode] = &item
		return nil
	}, xlsx.SkipEmptyRows)
	return
}

func rmisDiff(rmis map[string]*RmisRow, fmis map[string]*FmisRow) error {
	//1.查找rmis中无固定资产的
	wf, err := os.Create(fmt.Sprintf("RMIS中异常记录-%s.xlsx", time.Now().Format("20060102T150405")))
	if err != nil {
		return err
	}
	defer wf.Close()
	f := xlsx.NewFile()
	st1, _ := f.AddSheet("RMIS中无固定资产编码或者编码错误")
	st1.AddRow().WriteSlice([]string{"rmis序号", "RMIS编码", "序列号", "大类",
		"小类", "品牌", "型号", "固定资产编码", "币种", "价格"}, -1)
	st2, _ := f.AddSheet("RMIS中固定资产编码在FMIS中不存在")
	st2.AddRow().WriteSlice([]string{"rmis序号", "RMIS编码", "序列号", "大类", "小类", "品牌",

		"型号", "固定资产编码", "币种", "价格"}, -1)
	for _, v := range rmis {
		if v.BiZhong == "人民币" && v.Price != "" {
			price, err := strconv.ParseFloat(v.Price, 32)
			if err == nil && price < 2000 {
				continue
			}
		}
		if v.BiZhong == "美元" && v.Price != "" {
			price, err := strconv.ParseFloat(v.Price, 32)
			if err == nil && price*8 < 2000 {
				continue
			}
		}
		if v.FmsCode == "" || len(v.FmsCode) != 24 {
			row := st1.AddRow()
			row.WriteStruct(v, -1)
			continue
		}
		fmisRv := kvReverse(fmis)
		_, ok := fmisRv[v.ResourceCode]
		if !ok {
			st2.AddRow().WriteStruct(v, -1)
			continue
		}
	}
	return f.Write(wf)
}

type SKIP = uint8

const (
	_ SKIP = iota
	DIANZI
	JIJU
)

func fmisDiff(rmis map[string]*RmisRow, fmis map[string]*FmisRow, skip SKIP) error {
	//1.查找rmis中无固定资产的
	wf, err := os.Create(fmt.Sprintf("FMS中异常记录-%s.xlsx", time.Now().Format("20060102T150405")))
	if err != nil {
		return err
	}
	defer wf.Close()
	f := xlsx.NewFile()
	st1, _ := f.AddSheet("固定资产中无科技设备编码或者编码错误")
	st1.AddRow().WriteSlice([]string{
		"行号", "固定资产编码", "科技设备编码", "资产名称", "大类", "小类", "建卡日期",
		"品牌型号", "历史成本", "制造商", "功率", "序列号"}, -1)
	st2, _ := f.AddSheet("固定资产中科技设备编码在RMIS中不存在")
	st2.AddRow().WriteSlice([]string{
		"行号", "固定资产编码", "科技设备编码", "资产名称", "大类", "小类", "建卡日期",
		"品牌型号", "历史成本", "制造商", "功率", "序列号"}, -1)
	for _, v := range fmis {
		if skip == DIANZI {
			if v.BigType == "电子设备" {
				continue
			}
		}
		if skip == JIJU {
			if v.BigType == "其他机具设备" {
				continue
			}
		}
		if v.ResourceCode == "" || len(v.ResourceCode) != 12 {
			row := st1.AddRow()
			row.WriteStruct(v, -1)
			continue
		}
		rmisRv := kvReverse2(rmis)
		_, ok := rmisRv[v.FmsCode]
		if !ok {
			st2.AddRow().WriteStruct(v, -1)
			continue
		}
	}
	return f.Write(wf)
}

func kvReverse(m map[string]*FmisRow) map[string][]*FmisRow {
	result := make(map[string][]*FmisRow)
	for _, v := range m {
		item, ok := result[v.ResourceCode]
		if !ok {
			result[v.ResourceCode] = []*FmisRow{v}
		} else {
			result[v.ResourceCode] = append(item, v)
		}
	}
	return result
}

func kvReverse2(m map[string]*RmisRow) map[string][]*RmisRow {
	result := make(map[string][]*RmisRow)
	for _, v := range m {
		item, ok := result[v.FmsCode]
		if !ok {
			result[v.FmsCode] = []*RmisRow{v}
		} else {
			result[v.FmsCode] = append(item, v)
		}
	}
	return result
}
