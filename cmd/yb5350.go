/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	cp "github.com/otiai10/copy"
	"github.com/spf13/cobra"
	"github.com/thep0y/go-logger/log"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

type ParseType uint

const (
	Dword ParseType = 32
	Bit   ParseType = 1
)

type DataType int

const (
	FloatType       DataType = 2 //浮点型
	UnsignedIntType DataType = 0 //无符整型
)
const (
	YD2100      uint   = 33
	BlockSuffix string = "3 0 6 16 1000 0 0 0 100 0 0 0"
)

type BlockLine struct {
	DevId        uint      //设备ID
	FuncCode     uint      //功能码
	StartAddr    uint      //起始地址
	Length       uint      //长度
	ParseType    ParseType //解析类型
	ResponseTime uint      //响应时间默认1000
	DataType     DataType  //数据类型
	BlockType    uint      //块类型，一般为0
	DevType      uint      //设备类型 YD2100是33
	IntervalTime uint      //轮询时间 一般为100
	Soe          uint      //是否生成SOE 一般为否
}

var blocks = []BlockLine{
	{
		FuncCode:     3,
		StartAddr:    2998,
		Length:       6,
		ParseType:    Dword,
		ResponseTime: 1000,
		DataType:     FloatType,
		BlockType:    0,
		DevType:      YD2100,
		IntervalTime: 100,
		Soe:          0,
	},
	{
		FuncCode:     3,
		StartAddr:    3018,
		Length:       6,
		ParseType:    Dword,
		ResponseTime: 1000,
		DataType:     FloatType,
		BlockType:    0,
		DevType:      YD2100,
		IntervalTime: 100,
		Soe:          0,
	},
	{
		FuncCode:     3,
		StartAddr:    3026,
		Length:       6,
		ParseType:    Dword,
		ResponseTime: 1000,
		DataType:     FloatType,
		BlockType:    0,
		DevType:      YD2100,
		IntervalTime: 100,
		Soe:          0,
	},
	{
		FuncCode:     3,
		StartAddr:    3058,
		Length:       2,
		ParseType:    Dword,
		ResponseTime: 1000,
		DataType:     FloatType,
		BlockType:    0,
		DevType:      YD2100,
		IntervalTime: 100,
		Soe:          0,
	},
	{
		FuncCode:     3,
		StartAddr:    3066,
		Length:       2,
		ParseType:    Dword,
		ResponseTime: 1000,
		DataType:     FloatType,
		BlockType:    0,
		DevType:      YD2100,
		IntervalTime: 100,
		Soe:          0,
	},
	{
		FuncCode:     3,
		StartAddr:    3074,
		Length:       2,
		ParseType:    Dword,
		ResponseTime: 1000,
		DataType:     FloatType,
		BlockType:    0,
		DevType:      YD2100,
		IntervalTime: 100,
		Soe:          0,
	},
	{
		FuncCode:     3,
		StartAddr:    3082,
		Length:       2,
		ParseType:    Dword,
		ResponseTime: 1000,
		DataType:     FloatType,
		BlockType:    0,
		DevType:      YD2100,
		IntervalTime: 100,
		Soe:          0,
	},
	{
		FuncCode:     3,
		StartAddr:    3108,
		Length:       2,
		ParseType:    Dword,
		ResponseTime: 1000,
		DataType:     FloatType,
		BlockType:    0,
		DevType:      YD2100,
		IntervalTime: 100,
		Soe:          0,
	},
	{
		FuncCode:     3,
		StartAddr:    3204,
		Length:       4,
		ParseType:    Dword,
		ResponseTime: 1000,
		DataType:     UnsignedIntType,
		BlockType:    0,
		DevType:      YD2100,
		IntervalTime: 100,
		Soe:          0,
	},
	{
		FuncCode:     3,
		StartAddr:    3220,
		Length:       4,
		ParseType:    Dword,
		ResponseTime: 1000,
		DataType:     UnsignedIntType,
		BlockType:    0,
		DevType:      YD2100,
		IntervalTime: 100,
		Soe:          0,
	},
	{
		FuncCode:     3,
		StartAddr:    3240,
		Length:       4,
		ParseType:    Dword,
		ResponseTime: 1000,
		DataType:     UnsignedIntType,
		BlockType:    0,
		DevType:      YD2100,
		IntervalTime: 100,
		Soe:          0,
	},
	{
		FuncCode:     3,
		StartAddr:    8903,
		Length:       2,
		ParseType:    Bit,
		ResponseTime: 1000,
		DataType:     UnsignedIntType,
		BlockType:    0,
		DevType:      YD2100,
		IntervalTime: 100,
		Soe:          0,
	},
}
var enc = simplifiedchinese.GBK
var ycs = []string{
	"3204 0.00100394", "3240 1", "3220 1", "3058 100", "3074 100", "3066 100", "3082 10000", "3108 100", "2998 100",
	"3000 100", "3002 100", "3018 10", "3020 10", "3022 10", "3026 10", "3028 10", "3030 10",
}
var yxs = []string{
	"8903 0", "0 0", "65535 65535",
}

var ycs_pm4500 = []string{
	"3205 1", "3241 1", "3221 1", "3059 100", "3075 100", "3067 100", "3083 10000", "3109 100", "2999 100",
	"3001 100", "3003 100", "3019 10", "3021 10", "3023 10", "3027 10", "3029 10", "3031 10",
}
var yxs_pm4500 = []string{
	"8904 0", "0 0", "65535 65535",
}

func (line BlockLine) LineFormat() string {
	l := fmt.Sprintf("%d %d %d %d %d %d %d %d %d %d %d %s",
		line.DevId, line.FuncCode, line.StartAddr, line.Length, line.ParseType, line.ResponseTime,
		line.DataType, line.BlockType, line.DevType, line.IntervalTime, line.Soe, BlockSuffix)
	return l
}

func (line BlockLine) Write(w io.Writer) (n int, err error) {
	return w.Write([]byte(line.LineFormat()))
}

// yb5350Cmd represents the yb5350 command
var yb5350Cmd = &cobra.Command{
	Use:   "yb5350",
	Short: "更新kc521b中的5350仪表配置",
	Long:  `需要指定PCS3000中的设备ID`,
	Run: func(cmd *cobra.Command, args []string) {
		//需要更新的block块内容

		//源文件格式为gb2312

		//获取flag
		directory, err := cmd.Flags().GetString("target")
		if err != nil {
			log.Fatalf("获取目标目录失败:%v\n", directory)
		}
		log.Infof("目标目录:%s\n", directory)
		ids, err := cmd.Flags().GetIntSlice("ids")
		if err != nil {
			log.Fatalf("获取需要替换的设备ID组错误:%v\n", err)
		}
		log.Infof("需要替换的设备ID组:%v\n", ids)
		category, err := cmd.Flags().GetString("category")
		if err != nil {
			log.Fatalf("获取需要替换的表计类型错误:%v\n", err)
		}
		log.Infof("当前表计类型:%s\n", category)
		dir := filepath.Dir(directory)
		base := filepath.Base(directory) + "-bak-" + time.Now().Format("20060102-150405")
		backupDir := path.Join(dir, base)
		err = cp.Copy(directory, backupDir)
		if err != nil {
			log.Fatalf("备份KC521B配置目录失败（%s）:%v\n", backupDir, err)
		}
		log.Infof("已备份目录:%s\n", backupDir)
		log.Infof("1.开始处理目录（%s）中的block块文件!\n", directory)
		//1.先找到block文件，更新block的内容
		blockPath := path.Join(directory, "block")
		blockBakPath := path.Join(directory, "block.bak")
		if err = handleBlock(blockPath, blockBakPath, ids, category); err != nil {
			log.Fatalf("处理block文件发生错误:%v\n", err)
		}
		//重命名临时文件，删除旧文件
		if err = os.Remove(blockBakPath); err != nil {
			log.Fatal(err)
		}

		//2.更新device文件中的设备名称
		log.Infof("2.开始处理目录(%s)中的device文件!\n", directory)
		devPath := path.Join(directory, "device")
		devBakPath := path.Join(directory, "device.bak")
		if err = handleDevice(devPath, devBakPath, ids); err != nil {
			log.Fatalf("处理device文件发生错误:%v", err)
		}
		if err = os.Remove(devBakPath); err != nil {
			log.Fatal(err)
		}
		//3.更新yc文件内容
		log.Infof("3.开始处理目录（%s）中的YC文件!\n", directory)
		ycPath := path.Join(directory, "yc")
		ycBakPath := path.Join(directory, "yc.bak")
		if err = handleYc(ycPath, ycBakPath, ids, category); err != nil {
			log.Fatal(err)
		}
		if err = os.Remove(ycBakPath); err != nil {
			log.Fatal(err)
		}
		//4.更新yx文件内容
		log.Infof("4.开始处理目录（%s）中的YX文件!\n", directory)
		yxPath := path.Join(directory, "yx")
		yxBakPath := path.Join(directory, "yx.bak")
		if err = handleYx(yxPath, yxBakPath, ids, category); err != nil {
			log.Fatal(err)
		}
		if err = os.Remove(yxBakPath); err != nil {
			log.Fatal(err)
		}
		log.Infof("处理替换流程完成，请妥善保留备份目录（%s）并通过PCS3000验证是否替换的设备配置和信号在KC521B中是否正确！\n", backupDir)
		//w := transform.NewWriter(f, enc.NewEncoder())
		//_, err = w.Write([]byte("冲锋陷阵22\n"))
		//if err != nil {
		//	log.Printf("写入行错误:%v\n", err)
		//	return
		//}
		//fmt.Println("yb5350 called")
	},
}

type Find struct {
	DevID int  //发现的设备ID
	Count int  //发现的数量,同类设备应该都一样
	Found bool //是否发现了
	//FindIds map[int]bool     //设备是否已经处理
	//Diff    int              //总line和旧的比较差了多少
}

func (find *Find) Rest() {
	find.Found = false
	find.DevID = 0
}

func handleBlock(blockPath string, blockBakPath string, ids []int, category string) error {
	//读取文件，创建文件修改，删除旧文件
	if err := os.Rename(blockPath, blockBakPath); err != nil {
		return fmt.Errorf("重命名文件[%s]错误:%v", blockBakPath, err)
	}
	newF, err := os.Create(blockPath)
	if err != nil {
		return fmt.Errorf("创建新文件错误:%v", err)
	}
	defer newF.Close()
	oldF, err := os.Open(blockBakPath)
	if err != nil {
		log.Fatalf("打开block文件:%s 失败：%v\n", blockPath, err)
	}
	defer oldF.Close()
	rd := transform.NewReader(oldF, enc.NewDecoder())
	scan := bufio.NewScanner(rd)
	firstLine := true
	tempLines := make([]string, 0, 10)
	lineCount := 0
	var m = make(map[int]int)
	for _, id := range ids {
		m[id] = 1
	}

	for scan.Scan() {
		lineCount += 1
		if firstLine {
			firstLine = false
			continue
		}
		line := scan.Text()
		results := strings.Fields(line)
		if len(results) > 0 && len(results) != 23 {
			return fmt.Errorf("line内容不符合要求:%s", line)
		}
		devIdStr := results[0]
		devId, err := strconv.Atoi(devIdStr)
		if err != nil {
			return fmt.Errorf("处理第%d行内容的设备id发生错误:%v", lineCount, err)
		}
		//匹配上了
		if count, ok := m[devId]; ok {
			//只能复制一次，再次碰到后就不复制了
			if count >= 1 {
				for _, block := range blocks {
					temp := block
					temp.DevId = uint(devId)

					if category == "pm4500" {
						temp.StartAddr = block.StartAddr + 1
					}

					tempLines = append(tempLines, temp.LineFormat())
				}
				m[devId]--
			}
			continue
		}
		tempLines = append(tempLines, line)
	}
	writeLines := make([]string, 0, len(tempLines)+1)
	writeLines = append(writeLines, fmt.Sprintf("%d", len(tempLines)))
	writeLines = append(writeLines, tempLines...)
	for _, line := range writeLines {
		_, err = newF.WriteString(line + "\n")
		if err != nil {
			return fmt.Errorf("写入内容到新文件错误:%v", err)
		}
	}
	return nil
}
func handleDevice(devPath, devBakPath string, ids []int) error {
	//读取文件，创建文件修改，删除旧文件
	if err := os.Rename(devPath, devBakPath); err != nil {
		return fmt.Errorf("重命名文件[%s]错误:%v", devBakPath, err)
	}
	newF, err := os.Create(devPath)
	if err != nil {
		return fmt.Errorf("创建新文件错误:%v", err)
	}
	defer newF.Close()
	oldF, err := os.Open(devBakPath)
	if err != nil {
		log.Fatalf("打开yc文件:%s 失败：%v\n", devPath, err)
	}
	defer oldF.Close()
	rd := transform.NewReader(oldF, enc.NewDecoder())
	scan := bufio.NewScanner(rd)
	firstLine := true
	tempLines := make([]string, 0, 10)
	lineCount := 0
start:
	for scan.Scan() {
		lineCount += 1
		line := scan.Text()
		if firstLine {
			tempLines = append(tempLines, line)
			firstLine = false
			continue
		}
		results := strings.Fields(line)
		if len(results) == 0 {
			continue
		}
		if len(results) > 0 && len(results) != 9 {
			return fmt.Errorf("device文件第%d行内容分割长度不为9", lineCount)
		}
		devIdStr := results[0]
		devId, err := strconv.Atoi(devIdStr)
		if err != nil {
			return fmt.Errorf("处理第%d行内容的设备id发生错误:%v", lineCount, err)
		}
		for _, id := range ids {
			if devId == id {
				results[5] = "PM5350P"
				tempLines = append(tempLines, strings.Join(results, " "))
				goto start
			}
		}
		tempLines = append(tempLines, line)
	}
	w := transform.NewWriter(newF, enc.NewEncoder())
	for _, line := range tempLines {
		_, err = w.Write([]byte(line + "\n"))
		if err != nil {
			return fmt.Errorf("写入device文件发生错误:%v", err)
		}
	}
	return nil
}

func handleYc(ycPath, ycBakPath string, ids []int, category string) error {
	//读取文件，创建文件修改，删除旧文件
	if err := os.Rename(ycPath, ycBakPath); err != nil {
		return fmt.Errorf("重命名文件[%s]错误:%v", ycBakPath, err)
	}
	newF, err := os.Create(ycPath)
	if err != nil {
		return fmt.Errorf("创建新文件错误:%v", err)
	}
	defer newF.Close()
	oldF, err := os.Open(ycBakPath)
	if err != nil {
		log.Fatalf("打开yc文件:%s 失败：%v\n", ycPath, err)
	}
	defer oldF.Close()
	rd := transform.NewReader(oldF, enc.NewDecoder())
	scan := bufio.NewScanner(rd)
	firstLine := true
	tempLines := make([]string, 0, 10)
	lineCount := 0
	find := &Find{}
	curid := 0
start:
	for scan.Scan() {
		lineCount += 1
		line := scan.Text()
		if firstLine {
			tempLines = append(tempLines, line)
			firstLine = false
			continue
		}
		results := strings.Fields(line)
		if len(results) > 0 && len(results) != 15 {
			return fmt.Errorf("yc文件第%d行内容分割长度不为15", lineCount)
		}
		devIdStr := results[1]
		devId, err := strconv.Atoi(devIdStr)
		if err != nil {
			return fmt.Errorf("处理第%d行内容的设备id发生错误:%v", lineCount, err)
		}

		for _, id := range ids {
			if devId == id {
				if curid != 0 && curid != id {
					find.Count = 0
				}
				curid = id
				find.Found = true
				find.DevID = id
				find.Count += 1
				needReplace := ycs[find.Count-1]
				if category == "pm4500" {
					needReplace = ycs_pm4500[find.Count-1]
				}
				rs := strings.Fields(needReplace)
				if len(rs) < 2 {
					log.Errorf("分割字符串[%s]长度小于2", needReplace)
				}
				results[3] = rs[0]
				results[4] = rs[1]
				tempLines = append(tempLines, strings.Join(results, " "))
				goto start
			}
		}
		find.Rest()
		tempLines = append(tempLines, line)
	}
	w := transform.NewWriter(newF, enc.NewEncoder())
	for _, line := range tempLines {
		_, err = w.Write([]byte(line + "\n"))
		if err != nil {
			return fmt.Errorf("写入yc文件发生错误:%v", err)
		}
	}
	return nil
}

func handleYx(yxPath, yxBakPath string, ids []int, category string) error {
	//读取文件，创建文件修改，删除旧文件
	if err := os.Rename(yxPath, yxBakPath); err != nil {
		return fmt.Errorf("重命名文件[%s]错误:%v", yxBakPath, err)
	}
	newF, err := os.Create(yxPath)
	if err != nil {
		return fmt.Errorf("创建新文件错误:%v", err)
	}
	defer newF.Close()
	oldF, err := os.Open(yxBakPath)
	if err != nil {
		log.Fatalf("打开yx文件:%s 失败：%v\n", yxPath, err)
	}
	defer oldF.Close()
	rd := transform.NewReader(oldF, enc.NewDecoder())
	scan := bufio.NewScanner(rd)
	firstLine := true
	tempLines := make([]string, 0, 10)
	lineCount := 0
	find := &Find{}
	curid := 0
start:
	for scan.Scan() {
		lineCount += 1
		line := scan.Text()
		if firstLine {
			tempLines = append(tempLines, line)
			firstLine = false
			continue
		}
		results := strings.Fields(line)
		if len(results) > 0 && len(results) != 13 {
			return fmt.Errorf("yx文件第%d行内容分割长度不为13", lineCount)
		}
		devIdStr := results[1]
		devId, err := strconv.Atoi(devIdStr)
		if err != nil {
			return fmt.Errorf("处理第%d行内容的设备id发生错误:%v", lineCount, err)
		}

		for _, id := range ids {
			if devId == id {
				if curid != 0 && curid != id {
					find.Count = 0
				}
				curid = id
				find.Found = true
				find.DevID = id
				find.Count += 1
				needReplace := yxs[find.Count-1]
				if category == "pm4500" {
					needReplace = yxs_pm4500[find.Count-1]
				}
				rs := strings.Fields(needReplace)
				results[2] = rs[0]
				results[3] = rs[1]
				tempLines = append(tempLines, strings.Join(results, " "))
				goto start
			}
		}
		find.Rest()
		tempLines = append(tempLines, line)
	}
	w := transform.NewWriter(newF, enc.NewEncoder())
	for _, line := range tempLines {
		_, err = w.Write([]byte(line + "\n"))
		if err != nil {
			return fmt.Errorf("写入yx文件发生错误:%v", err)
		}
	}
	return nil
}
func init() {
	kc521bCmd.AddCommand(yb5350Cmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	yb5350Cmd.PersistentFlags().StringP("target", "t", "", "指定kc521b的配置文件夹路径，需要先从服务器上下载")
	yb5350Cmd.Flags().IntSliceP("ids", "i", []int{}, "需要指定替换为PM5350表计的设备ID")
	yb5350Cmd.Flags().StringP("category", "c", "yb5350", "指定替换的表计类型，默认yb5350,支持yb5350,pm4500表计")
	if err := yb5350Cmd.MarkPersistentFlagRequired("target"); err != nil {
		log.Errorf("设置target为永久flag失败:%v\n", err)
	}
	if err := yb5350Cmd.MarkFlagRequired("ids"); err != nil {
		log.Errorf("设置ids为需要flag失败:%v\n", err)
	}
	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// yb5350Cmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}
