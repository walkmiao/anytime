package cmd

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/tealeg/xlsx/v3"
)

var (
	smartBusInputFile string
	smartBusOutput    string
	smartBusSheet     string
)

type smartBusRecord struct {
	CabinetName string
	DeviceName  string
	PowerModel  string
	PDUSwitchNo string
}

var smartBusCmd = &cobra.Command{
	Use:   "smartbus",
	Short: "根据 Excel 生成智能母线配置表",
	Long:  `从 Excel 中按每 3 列一个区块解析智能母线配置，区块字段依次为机柜、pdu上、pdu下。`,
	RunE:  runSmartBus,
}

func init() {
	rootCmd.AddCommand(smartBusCmd)

	smartBusCmd.Flags().StringVarP(&smartBusInputFile, "file", "f", "", "输入 Excel 文件路径")
	smartBusCmd.Flags().StringVarP(&smartBusOutput, "out", "o", "", "输出 Excel 文件路径，默认自动生成")
	smartBusCmd.Flags().StringVarP(&smartBusSheet, "sheet", "s", "", "指定 sheet 名称，默认读取第一个 sheet")
	_ = smartBusCmd.MarkFlagRequired("file")
}

func runSmartBus(_ *cobra.Command, _ []string) error {
	wb, err := xlsx.OpenFile(smartBusInputFile)
	if err != nil {
		return fmt.Errorf("打开 Excel 文件失败: %w", err)
	}
	if len(wb.Sheets) == 0 {
		return fmt.Errorf("Excel 文件中没有 sheet")
	}

	sheets, err := selectSmartBusSheets(wb, smartBusSheet)
	if err != nil {
		return err
	}

	outputFile := smartBusOutput
	if strings.TrimSpace(outputFile) == "" {
		outputFile = fmt.Sprintf("smartbus-config-%s.xlsx", time.Now().Format("20060102-150405"))
	}

	out := xlsx.NewFile()
	totalRecords := 0
	for _, sheet := range sheets {
		headers, err := readRowCells(sheet, 0)
		if err != nil {
			return fmt.Errorf("读取 sheet[%s] 表头失败: %w", sheet.Name, err)
		}
		if len(headers) == 0 {
			return fmt.Errorf("sheet[%s] 表头为空，无法识别区块", sheet.Name)
		}
		if len(headers)%3 != 0 {
			return fmt.Errorf("sheet[%s] 表头列数不是 3 的整数倍，当前列数: %d", sheet.Name, len(headers))
		}

		sheetRecords, err := buildSmartBusRecords(sheet, len(headers)/3)
		if err != nil {
			return err
		}
		if len(sheetRecords) == 0 {
			continue
		}
		if err := writeSmartBusSheet(out, sheet.Name, sheetRecords); err != nil {
			return err
		}
		totalRecords += len(sheetRecords)
	}
	if totalRecords == 0 {
		return fmt.Errorf("未解析到有效的智能母线配置数据")
	}

	if err := saveSmartBusOutput(out, outputFile); err != nil {
		return err
	}

	fmt.Fprintf(os.Stdout, "生成成功，共 %d 条配置，输出文件: %s\n", totalRecords, outputFile)
	return nil
}

func selectSmartBusSheets(wb *xlsx.File, sheetName string) ([]*xlsx.Sheet, error) {
	if strings.TrimSpace(sheetName) == "" {
		return wb.Sheets, nil
	}
	for _, sheet := range wb.Sheets {
		if sheet.Name == sheetName {
			return []*xlsx.Sheet{sheet}, nil
		}
	}
	return nil, fmt.Errorf("未找到指定 sheet: %s", sheetName)
}

func buildSmartBusRecords(sheet *xlsx.Sheet, blockCount int) ([]*smartBusRecord, error) {
	recordsAll := make([]*smartBusRecord, 0)
	lastCabinets := make([]string, blockCount)
	for rowIndex := 1; rowIndex < sheet.MaxRow; rowIndex++ {
		cells, err := readRowCells(sheet, rowIndex)
		if err != nil {
			return nil, fmt.Errorf("读取第 %d 行失败: %w", rowIndex+1, err)
		}
		if isAllEmpty(cells) {
			continue
		}

		for blockIndex := 0; blockIndex < blockCount; blockIndex++ {
			base := blockIndex * 3
			cabinet := strings.TrimSpace(getCellValue(cells, base))
			if cabinet != "" {
				lastCabinets[blockIndex] = cabinet
			} else {
				cabinet = lastCabinets[blockIndex]
			}
			pduUp := getCellValue(cells, base+1)
			pduDown := getCellValue(cells, base+2)

			if cabinet == "备用" || cabinet == "" {
				continue
			}
			if pduUp == "" && pduDown == "" {
				continue
			}

			cabinetName := buildCabinetName(sheet.Name, cabinet)
			if pduUp != "" {
				records, err := newSmartBusRecord(sheet.Name, cabinetName, pduUp)
				if err != nil {
					return nil, fmt.Errorf("第 %d 行第 %d 个区块的 pdu上 解析失败: %w", rowIndex+1, blockIndex+1, err)
				}
				recordsAll = append(recordsAll, records...)
			}
			if pduDown != "" {
				records, err := newSmartBusRecord(sheet.Name, cabinetName, pduDown)
				if err != nil {
					return nil, fmt.Errorf("第 %d 行第 %d 个区块的 pdu下 解析失败: %w", rowIndex+1, blockIndex+1, err)
				}
				recordsAll = append(recordsAll, records...)
			}
		}
	}
	return recordsAll, nil
}

func writeSmartBusSheet(out *xlsx.File, sheetName string, records []*smartBusRecord) error {
	sheet, err := out.AddSheet(sheetName)
	if err != nil {
		return fmt.Errorf("创建输出 sheet[%s] 失败: %w", sheetName, err)
	}

	header := sheet.AddRow()
	header.AddCell().SetString("机柜名称")
	header.AddCell().SetString("设备名称")
	header.AddCell().SetString("功率信号")
	header.AddCell().SetString("PDU开关编号")

	for _, record := range records {
		row := sheet.AddRow()
		row.AddCell().SetString(record.CabinetName)
		row.AddCell().SetString(record.DeviceName)
		row.AddCell().SetString(record.PowerModel)
		row.AddCell().SetString(record.PDUSwitchNo)
	}
	return nil
}

func saveSmartBusOutput(out *xlsx.File, outputFile string) error {
	if err := out.Save(outputFile); err != nil {
		return fmt.Errorf("保存输出文件失败: %w", err)
	}
	return nil
}

func readRowCells(sheet *xlsx.Sheet, rowIndex int) ([]string, error) {
	row, err := sheet.Row(rowIndex)
	if err != nil {
		return nil, err
	}
	cells := make([]string, 0)
	err = row.ForEachCell(func(c *xlsx.Cell) error {
		cells = append(cells, strings.TrimSpace(c.String()))
		return nil
	})
	return cells, err
}

func isAllEmpty(cells []string) bool {
	for _, cell := range cells {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

var smartBusPDURegex = regexp.MustCompile(`^([A-Za-z]+)(\d+)-(?:I?BOX)(\d+)-N(\d+)$`)

func newSmartBusRecord(sheetName, cabinetName, pdu string) ([]*smartBusRecord, error) {
	match := smartBusPDURegex.FindStringSubmatch(strings.TrimSpace(pdu))
	if len(match) != 5 {
		return nil, fmt.Errorf("PDU 格式不符合预期: %s", pdu)
	}

	lineCode := strings.ToUpper(match[1])
	deviceNo, err := strconv.Atoi(match[2])
	if err != nil {
		return nil, fmt.Errorf("无法解析设备编号: %s", match[2])
	}
	iboxNo, err := strconv.Atoi(match[3])
	if err != nil {
		return nil, fmt.Errorf("无法解析 IBOX 编号: %s", match[3])
	}
	phaseNo, err := strconv.Atoi(match[4])
	if err != nil {
		return nil, fmt.Errorf("无法解析 N 编号: %s", match[4])
	}
	records := make([]*smartBusRecord, 0, 10)
	//命中6107且非EF列的机柜

	if sheetName == "6107" && deviceNo != 10 && deviceNo != 9 {
		deviceLocal := buildDeviceName(sheetName, deviceNo)
		pduSwitchNo := strings.TrimSpace(pdu)
		records = append(records, &smartBusRecord{
			CabinetName: cabinetName,
			DeviceName:  deviceLocal,
			PowerModel:  fmt.Sprintf("%s-BOX%d-N%d%s相有功功率", lineCode, iboxNo, phaseNo, "A"),
			PDUSwitchNo: pduSwitchNo,
		}, &smartBusRecord{
			CabinetName: cabinetName,
			DeviceName:  deviceLocal,
			PowerModel:  fmt.Sprintf("%s-BOX%d-N%d%s相有功功率", lineCode, iboxNo, phaseNo, "B"),
			PDUSwitchNo: pduSwitchNo,
		}, &smartBusRecord{
			CabinetName: cabinetName,
			DeviceName:  deviceLocal,
			PowerModel:  fmt.Sprintf("%s-BOX%d-N%d%s相有功功率", lineCode, iboxNo, phaseNo, "C"),
			PDUSwitchNo: pduSwitchNo,
		})
	} else {
		records = []*smartBusRecord{
			{
				CabinetName: cabinetName,
				DeviceName:  buildDeviceName(sheetName, deviceNo),
				PowerModel:  buildPowerModel(lineCode, iboxNo, phaseNo),
				PDUSwitchNo: strings.TrimSpace(pdu),
			}}
	}

	return records, nil
}

func buildCabinetName(sheetName, cabinet string) string {
	return "J" + strings.TrimSpace(sheetName) + "-" + strings.TrimSpace(cabinet)
}

func buildDeviceName(sheetName string, deviceNo int) string {
	return fmt.Sprintf("J%s-XMX-A-B-%02d", sheetName, deviceNo)
}

func buildPowerModel(lineCode string, iboxNo, phaseNo int) string {
	return fmt.Sprintf("%s-BOX%d-N%d%s相有功功率", lineCode, iboxNo, phaseNo, phaseSuffix(phaseNo))
}

func phaseSuffix(phaseNo int) string {
	switch (phaseNo - 1) % 3 {
	case 0:
		return "A"
	case 1:
		return "B"
	default:
		return "C"
	}
}
