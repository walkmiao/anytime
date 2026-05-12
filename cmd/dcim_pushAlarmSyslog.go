package cmd

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/spf13/cobra"
)

var (
	addr     string
	cookie   string
	deviceId int
	pageSize int
	pageNum  int
	order    string
	matchReg string
	onebyOne bool
)

var pushAlarmSyslogCmd = &cobra.Command{
	Use:   "pushAlarmSyslog -a http://192.168.1.100:8080 -c 123456 -id 1 -match 模块\\d+(异常|电池放电) --pagenum 1 --onebyone",
	Short: "根据设备ID查询信号和告警，并将告警上送到 syslog",
	Long:  `先根据设备ID查询信号列表，找到指定信号ID；再根据该信号ID查询告警列表；最后将告警ID逐条上送到 syslog。`,
	RunE:  addAlarmToSyslog,
}

func init() {
	dcimCmd.AddCommand(pushAlarmSyslogCmd)

	pushAlarmSyslogCmd.Flags().StringVarP(&addr, "addr", "a", "", "服务器地址 (必需)")
	pushAlarmSyslogCmd.Flags().StringVarP(&cookie, "cookie", "c", "", "Cookie 字符串 (必需)")
	pushAlarmSyslogCmd.Flags().IntVarP(&deviceId, "deviceid", "i", 1, "设备ID (必需)")
	pushAlarmSyslogCmd.Flags().IntVar(&pageSize, "pagesize", 100, "查询设备信号列表的分页大小")
	pushAlarmSyslogCmd.Flags().IntVar(&pageNum, "pagenum", 1, "查询设备信号列表的起始页码")
	pushAlarmSyslogCmd.Flags().StringVar(&order, "order", "asc", "查询设备信号列表的排序方式")
	pushAlarmSyslogCmd.Flags().StringVar(&matchReg, "match", "", "用于匹配 metricName 的正则表达式 (必需)")
	pushAlarmSyslogCmd.Flags().BoolVar(&onebyOne, "onebyone", false, "是否逐条上送到 syslog")
	if err := pushAlarmSyslogCmd.MarkFlagRequired("addr"); err != nil {
		log.Printf("标记 addr 标志为必需失败: %v\n", err)
	}
	if err := pushAlarmSyslogCmd.MarkFlagRequired("cookie"); err != nil {
		log.Printf("标记 cookie 标志为必需失败: %v\n", err)
	}
	if err := pushAlarmSyslogCmd.MarkFlagRequired("deviceid"); err != nil {
		log.Printf("标记 deviceid 标志为必须失败:%v\n", err)
	}
	if err := pushAlarmSyslogCmd.MarkFlagRequired("match"); err != nil {
		log.Printf("标记 match 标志为必须失败:%v\n", err)
	}
}

func addAlarmToSyslog(cmd *cobra.Command, args []string) error {
	client := newDCIMClient(addr, cookie)

	fmt.Fprintf(os.Stdout, "开始查询设备 %d 的信号列表\n", deviceId)
	signals, err := FetchSignalListByDeviceID(client, strconv.Itoa(deviceId), pageSize, pageNum, order)
	if err != nil {
		return fmt.Errorf("查询信号列表失败: %w", err)
	}
	fmt.Fprintf(os.Stdout, "查询到 %d 条信号记录\n", len(signals))

	matchedMetrics, err := FindSignalID(signals, matchReg)
	if err != nil {
		return fmt.Errorf("匹配信号名称失败: %w", err)
	}
	fmt.Fprintf(os.Stdout, "匹配到 %d 条 metric\n", len(matchedMetrics))

	alarmIds := make([]int, 0)
	for _, signal := range matchedMetrics {
		alarms, err := FetchAlarmListBySignalID(client, signal.MetricId, pageSize, pageNum, order)
		if err != nil {
			fmt.Fprintf(os.Stdout, "查询告警列表失败 signalID=%d: %v\n", signal.MetricId, err)
			continue
		}
		fmt.Fprintf(os.Stdout, "信号 %s 查询到 %d 条告警记录\n", signal.MetricName, len(alarms))
		for i := 0; i < len(alarms); i++ {
			alarmIds = append(alarmIds, alarms[i].RuleId)
		}

	}

	fmt.Fprintf(os.Stdout, "获取当前设备共 %d条告警规则\n", len(alarmIds))
	if onebyOne {
		log.Printf("命令设置了一个接一个插入告警规则...")
		for _, ruleId := range alarmIds {
			content, err := json.Marshal(&InsertSyslog{
				RuleId:       []int{ruleId},
				UpAlarmLevel: "6",
			})
			if err != nil {
				return err
			}
			err = client.postJson(dcimInsertSyslog, string(content))
			if err != nil {
				log.Printf("插入告警[告警ID=%d]到 syslog 失败: %v\n", ruleId, err)
				continue
			}
			fmt.Fprintf(os.Stdout, "插入设备Id:%d 告警:%d 条到 syslog 成功\n", deviceId, ruleId)
		}
	} else {
		content, err := json.Marshal(&InsertSyslog{
			RuleId:       alarmIds,
			UpAlarmLevel: "6",
		})
		if err != nil {
			return err
		}
		err = client.postJson(dcimInsertSyslog, string(content))
		if err != nil {
			return fmt.Errorf("插入告警到 syslog 失败: %w", err)
		}
		fmt.Fprintf(os.Stdout, "插入设备Id:%s 告警:%d 条到 syslog 成功\n", deviceId, len(alarmIds))
	}

	return nil
}
