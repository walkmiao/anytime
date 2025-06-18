package consts

import (
	"errors"
	"github.com/elliotchance/orderedmap/v2"
	"strings"
)

type columnIndex = int
type ColumnInfo struct {
	Index  columnIndex `json:"index" dc:"excel的列号"`
	CnNAME string      `json:"cnName" dc:"中文列名"`
}

var ColumnMap = orderedmap.NewOrderedMap[string, ColumnInfo]()

type RmisFullRow struct {
	ResourceCode    string `json:"resourceCode" xlsx:"0" dc:"资源编码"`
	SN              string `json:"sn" xlsx:"1" dc:"序列号"`                  //序列号
	Status          string `json:"status" xlsx:"6" dc:"物理状态"`             //物理状态
	User            string `json:"user" xlsx:"7" dc:"使用人"`                //使用人
	UseDepartment   string `json:"useDepartment" xlsx:"8" dc:"使用部门"`      //使用部门
	UseEnv          string `json:"useEnv" xlsx:"10" dc:"使用环境"`            //使用环境
	HaveContract    string `json:"haveContract" xlsx:"14" dc:"是否有合同"`     //是否有合同
	Contract        string `json:"contract" xlsx:"15" dc:"合同编号"`          //设备合同编号
	RenewalContract string `json:"renewalContract" xlsx:"16" dc:"续保合同编号"` //续保合同编号
	Price           string `json:"price" xlsx:"18" dc:"价格"`               //价格
	RawMan          string `json:"rawMan" xlsx:"22" dc:"原厂商"`             //原厂商
	ServiceMan      string `json:"serviceMan" xlsx:"24" dc:"服务商"`         //服务商
	SupplyMan       string `json:"supplyMan" xlsx:"25" dc:"供应商"`          //供应商
	Source          string `json:"source" xlsx:"26" dc:"来源"`              //来源
	Depot           string `json:"depot" xlsx:"27" dc:"仓库号"`              //仓库号
	DepotStatus     string `json:"depotStatus" xlsx:"28" dc:"库状态"`        //库状态
	Getter          string `json:"getter" xlsx:"34" dc:"领用人"`             //领用人
	BuyDate         string `json:"buyDate" xlsx:"35" dc:"购置日期"`           //购置日期
	InstallDate     string `json:"installDate" xlsx:"36" dc:"安装日期"`       //安装日期
	BaoxiuMonth     string `json:"baoxiuMonth" xlsx:"37" dc:"保修期(月)"`     //保修期(月)
	BaoxiuBegin     string `json:"baoxiuBegin" xlsx:"40" dc:"保修开始日期"`     //保修开始日期
	BaoxiuEnd       string `json:"baoxiuEnd" xlsx:"41" dc:"保修终止日期"`       //保修终止日期
	InstallArea     string `json:"installArea" xlsx:"42" dc:"安装地点"`       //安装地点
	DevicePosition  string `json:"devicePosition" xlsx:"44" dc:"设备位置"`    //设备位置
	FmsCode         string `json:"fmsCode" xlsx:"51" dc:"固定资产编码"`         //固定资产编码
	ErrorCode       string `json:"errorCode"`
}

// 序列号是否为空
func (row RmisFullRow) SNNotEmpty() (e error) {
	if len(row.SN) <= 0 {
		e = errors.New("序列号不能为空")
	}
	return
}

// 在有合同的情况下合同号是否为空
func (row RmisFullRow) ContractEmpty() (e error) {
	if strings.Contains(row.HaveContract, "有") {
		if len(row.Contract) <= 0 {
			e = errors.New("在有合同的情况下合同号不能为空")
			return
		}
	}
	return
}

//func (row RmisFullRow) SNUnique(all []*RmisFullRow) (result bool, tip string) {
//	var m map[string][]*RmisFullRow
//	for _,item:=range all{
//		_,ok:=m[item.SN]
//		if !ok{
//			m[item.SN]=[]*RmisFullRow{item}
//		}else{
//			m[item.SN] = append(m[item.SN],item)
//		}
//	}
//	for
//
//	if len(row.SN) <= 0 {
//		return false, "序列号为空"
//	}
//	return
//}

//func init() {
//	ColumnMap.Set("ResourceCode", ColumnInfo{0, "资源编码"})
//	ColumnMap.Set("", ColumnInfo{1, "序列号"})
//	ColumnMap.Set("status", ColumnInfo{6, "物理状态"})
//	ColumnMap.Set("user", ColumnInfo{7, "使用人"})
//	ColumnMap.Set("use_department", ColumnInfo{8, "使用部门"})
//	ColumnMap.Set("use_env", ColumnInfo{10, "使用环境"})
//	ColumnMap.Set("contract", ColumnInfo{15, "合同编号"})
//	ColumnMap.Set("renewal_contract", ColumnInfo{16, "续保合同号"})
//	ColumnMap.Set("price", ColumnInfo{18, "价格"})
//	ColumnMap.Set("raw_man", ColumnInfo{22, "原厂商"})
//	ColumnMap.Set("service_man", ColumnInfo{24, "服务商"})
//	ColumnMap.Set("supply_man", ColumnInfo{25, "供应商"})
//	ColumnMap.Set("source", ColumnInfo{26, "来源"})
//	ColumnMap.Set("depot", ColumnInfo{27, "仓库号"})
//	ColumnMap.Set("depot_status", ColumnInfo{28, "库状态"})
//	ColumnMap.Set("getter", ColumnInfo{34, "领用人"})
//	ColumnMap.Set("buy_date", ColumnInfo{35, "购置日期"})
//	ColumnMap.Set("install_date", ColumnInfo{36, "安装日期"})
//	ColumnMap.Set("baoxiu_month", ColumnInfo{37, "保修期(月)"})
//	ColumnMap.Set("baoxiu_begin", ColumnInfo{40, "保修开始日期"})
//	ColumnMap.Set("baoxiu_end", ColumnInfo{41, "保修结束日期"})
//	ColumnMap.Set("install_area", ColumnInfo{42, "安装地点"})
//	ColumnMap.Set("device_position", ColumnInfo{44, "设备位置"})
//	ColumnMap.Set("fms_code", ColumnInfo{51, "固定资产编号"})
//}
