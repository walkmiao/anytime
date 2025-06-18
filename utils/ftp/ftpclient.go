package ftp

import (
	"anytime/utils"
	"bufio"
	"errors"
	"fmt"
	"github.com/jlaffaye/ftp"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var Cfg FtpConfig

func ParseConfig() {
	viper.SetConfigFile("config/ftp.yaml")
	if err := viper.ReadInConfig(); err != nil {
		panic(fmt.Sprintf("读取ftp配置文件出错:%v", err))
	}
	if err := viper.Unmarshal(&Cfg); err != nil {
		panic(fmt.Sprintf("解析ftp配置文件出错:%v", err))
	}
	if len(Cfg.Kc521bs) != 6 {
		Cfg.Kc521bs = []string{
			"76.193.110.133",
			"76.193.110.169",
			"76.193.110.181",
			"76.193.110.134",
			"76.193.110.140",
			"76.193.110.166",
		}
	}
	logrus.Info("解析ftp配置文件成功")
}

type FtpConfig struct {
	Accounts []*Account `yaml:"accounts"`
	Kc521bs  []string   `yaml:"kc521b"`
	*Fetch   `yaml:"fetch"`
	*Reboot  `yaml:"reboot"`
}

type Reboot struct {
	LineEnd string `yaml:"lineEnd"`
}

type Fetch struct {
	Timeout    uint     `yaml:"timeout"`
	ServerPath string   `yaml:"serverPath"`
	StorePath  string   `yaml:"storePath"`
	Files      []string `yaml:"files"`
	Filters    string   `yaml:"filters"`
}

type Account struct {
	User     string `yaml:"user"`
	Password string `yaml:"password"`
}

// FTPServer
type FTPServer struct {
	currentDir string
	Addr       string
	Name       string
	EditDir    string
	EditFiles  []string
	Upload     bool
	*ftp.ServerConn
	*logrus.Logger
}

// FetchConfig
type FetchConfig struct {
	ServerPath, StorePath string
	Filters               string
	Timeout               time.Duration
}

func (s *FTPServer) Connect() error {
	if s.Logger == nil {
		s.Logger = logrus.New()
	}
	conn, err := ftp.Dial(s.Addr, ftp.DialWithTimeout(time.Second*time.Duration(Cfg.Timeout)))
	if err != nil {
		return fmt.Errorf("连接ftp服务发生错误:%v", err)
	}

	var errLogin error
	//可能有2个账户，密码不一样都试一下
	for _, account := range Cfg.Accounts {
		if errLogin = conn.Login(account.User, account.Password); errLogin != nil {
			continue
		}
		break
	}
	if errLogin != nil {
		return errLogin
	}
	s.ServerConn = conn
	s.Infof("连接到FTP服务:%s成功", s.Addr)
	return nil
}

func (s *FTPServer) WalkAndBuild() error {
	//先把指定的文件单独拿出来
	if s.EditDir == "" {
		s.EditDir = "./edit"
	}
	if len(s.EditFiles) == 0 {
		s.EditFiles = []string{
			"port", "device", "trnyx", "trnyc", "trnym",
		}
	}
	if s.ServerConn == nil {
		return errors.New("尚未成功连接到Ftp服务")
	}
	w := s.Walk(Cfg.ServerPath)
	if err := s.HandlerWalker(w); err != nil {
		return fmt.Errorf("Ftp walker发生错误:%v", err)
	}

	if err := utils.Zip(s.TargetDirByTime(), s.ZipName(), s.Name); err != nil {
		return fmt.Errorf("压缩文件发生错误:%v", err)
	}
	//return s.ServerConn.Quit()
	return nil
}

func (s *FTPServer) Work() error {
	if err := s.Connect(); err != nil {
		return err
	}
	if err := s.WalkAndBuild(); err != nil {
		return err
	}
	if err := s.HandleFile(); err != nil {
		return err
	}
	if s.Upload {
		//if err := s.Connect(); err != nil {
		//	s.Errorf("重连Ftp服务失败:%v", err)
		//	return nil
		//}
		if err := s.UploadEditFiles(); err != nil {
			return fmt.Errorf("上传文件过程中发生错误:%v", err)
		}
	}
	return nil
}

func askForConfirm(promt string) bool {
	var s string
	fmt.Printf("%s (Y/N):\n", promt)
	_, err := fmt.Scan(&s)
	if err != nil {
		return false
	}
	s = strings.TrimSpace(s)
	s = strings.ToLower(s)
	return s == "y" || s == "yes"
}

func (s *FTPServer) HandlerWalker(w *ftp.Walker) error {
	if err := os.MkdirAll(s.TargetDirByTime(), os.ModePerm); err != nil {
		return err
	}
	for w.Next() {
		entry := w.Stat()
		curPath := w.Path()
		err := s.HandleEntry(entry, curPath)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *FTPServer) ZipName() string {
	return path.Join(s.BaseDir(), filepath.Base(s.currentDir)+".zip")
}

// TargetDirByTime  basedir+当前时间戳
func (s *FTPServer) TargetDirByTime() string {
	if s.currentDir == "" {
		s.currentDir = path.Join(s.BaseDir(), time.Now().Format("20060102"))
	}
	return s.currentDir
}

// BaseDir 自定义存储路径+ftp服务器名+ip
func (s *FTPServer) BaseDir() string {
	ip, err := s.IP()
	if err != nil {
		panic(err)
	}
	base := fmt.Sprintf("%s[%s]", s.Name, ip)
	if s.Name == "" {
		base = fmt.Sprintf("%s", ip)
	}
	return path.Join(Cfg.Fetch.StorePath, base)
}

func (s *FTPServer) IP() (ip string, err error) {
	if s.Addr == "" {
		err = errors.New("ftp服务地址尚未设置")
		return
	}
	sp := strings.Split(s.Addr, ":")
	if len(sp) != 2 {
		err = errors.New("addr格式不是IP:PORT")
		return
	}
	ip = sp[0]
	return
}

func (s *FTPServer) HandleEntry(entry *ftp.Entry, curPath string) error {
	switch t := entry.Type; t {
	case ftp.EntryTypeFolder:
		willMkdir := path.Join(s.TargetDirByTime(), curPath)
		if err := os.MkdirAll(willMkdir, os.ModePerm); err != nil {
			return err
		}
		walker := s.Walk(curPath)
		if err := s.HandlerWalker(walker); err != nil {
			return err
		}
	case ftp.EntryTypeFile:
		//需要跳过类似so这些文件
		if s.Filter(Cfg.Fetch.Filters, entry.Name) {
			break
		}
		filepath := path.Join(s.TargetDirByTime(), curPath)
		if entry.Size == 0 {
			fs, err := os.OpenFile(filepath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.ModePerm)
			if err != nil {
				return fmt.Errorf("打开文件：%s 发生错误:%v", filepath, err)
			}
			return fs.Close()
		}
		resp, err := s.Retr(curPath)
		if err != nil {
			return err
		}
		var needEdit bool
		for _, fs := range s.EditFiles {
			if entry.Name == fs {
				needEdit = true
				break
			}
		}
		if err = s.WriteRespToFile(resp, filepath, needEdit, entry.Name); err != nil {
			return fmt.Errorf("写入文件流到文件：%s 失败：%v", filepath, err)
		}

	}
	return nil
}
func DirExists(path string) bool {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return false
	}
	return info.IsDir()
}

func (s *FTPServer) WriteRespToFile(resp *ftp.Response, path string, needEdit bool, name string) error {
	fs, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, os.ModePerm)
	if err != nil {
		return fmt.Errorf("写入文件：%s 错误:%v", path, err)
	}

	defer fs.Close()
	_, err = io.Copy(fs, resp)
	if err != nil {
		return fmt.Errorf("复制文件流到文件错误:%v", err)
	}
	//复制文件port，device，trynyx、yc，ym
	if needEdit {
		editPath := filepath.Join(s.EditDir, name)
		if !DirExists(s.EditDir) {
			if err = os.MkdirAll(s.EditDir, os.ModePerm); err != nil {
				return fmt.Errorf("创建目录%s出错:%v", s.EditDir, err)
			}
		}

		cf, err2 := os.Create(editPath)
		if err2 != nil {
			return fmt.Errorf("创建文件：%s失败", err2)
		}
		//复制文件流到新创建的要修改文件中
		fs.Seek(0, io.SeekStart)
		_, err = io.Copy(cf, fs)
		if err != nil {
			return fmt.Errorf("复制文件%s到edit目录出错:%v", name, err)
		}
		cf.Close()
		s.Logger.Infof("复制文件%s到edit目录:%s 成功", name, editPath)
	}
	if err = resp.Close(); err != nil {
		return fmt.Errorf("关闭文件流错误:%v", err)
	}
	return nil
}
func (s *FTPServer) Filter(expr string, file string) bool {
	if expr == "" {
		return false
	}
	checks := strings.Split(expr, "|")
	for _, check := range checks {
		if strings.Contains(file, check) {
			return true
		}
	}
	return false
}

// 处理文件
func (s *FTPServer) HandleFile() error {
	//编辑port文件，添加104转发
	if len(s.EditFiles) != 5 {
		return errors.New("当前需要处理的文件数不为5")
	}
	port := path.Join(s.EditDir, s.EditFiles[0])
	portBak := path.Join(s.EditDir, s.EditFiles[0]+".bak")
	portIds, err := s.handlePort(port, portBak)
	if err != nil {
		return err
	}
	device := path.Join(s.EditDir, s.EditFiles[1])
	deviceBak := path.Join(s.EditDir, s.EditFiles[1]+".bak")
	deviceIds, err2 := s.handleDevice(device, deviceBak, portIds)
	if err2 != nil {
		return err2
	}

	trnyx := path.Join(s.EditDir, s.EditFiles[2])
	trnyxBak := path.Join(s.EditDir, s.EditFiles[2]+".bak")
	if err = s.handleTrn("trnyx", trnyx, trnyxBak, deviceIds); err != nil {
		return err
	}
	trnyc := path.Join(s.EditDir, s.EditFiles[3])
	trnycBak := path.Join(s.EditDir, s.EditFiles[3]+".bak")
	if err = s.handleTrn("trnyc", trnyc, trnycBak, deviceIds); err != nil {
		return err
	}
	trnym := path.Join(s.EditDir, s.EditFiles[4])
	trnymBak := path.Join(s.EditDir, s.EditFiles[4]+".bak")
	if err = s.handleTrn("trnym", trnym, trnymBak, deviceIds); err != nil {
		return err
	}
	return nil
}

func (s *FTPServer) handlePort(portPath, portBakPath string) (addPortIds []int, err error) {
	//读取文件，创建文件修改，删除旧文件
	if err = os.Rename(portPath, portBakPath); err != nil {
		err = fmt.Errorf("重命名文件[%s]错误:%v", portBakPath, err)
		return
	}
	newF, err := os.Create(portPath)
	if err != nil {
		err = fmt.Errorf("创建新文件错误:%v", err)
	}
	defer newF.Close()
	oldF, err := os.Open(portBakPath)
	if err != nil {
		err = fmt.Errorf("打开port文件:%s 失败：%v\n", portBakPath, err)
	}

	defer oldF.Close()
	rd := transform.NewReader(oldF, simplifiedchinese.GBK.NewDecoder())
	scan := bufio.NewScanner(rd)
	firstLine := true
	tempLines := make([]string, 0, 10)
	lineCount := 0
	maxPortId := 0 //找到当前最大的portId
	for scan.Scan() {
		lineCount += 1
		line := scan.Text()
		if firstLine {
			//+3后再放进去
			addLine, err2 := strconv.Atoi(line)
			if err2 != nil {
				err = fmt.Errorf("port文件转换第一行数字发生错误:%v", err2)
				return
			}
			tempLines = append(tempLines, strconv.Itoa(addLine+3))
			firstLine = false
			continue
		}
		results := strings.Split(line, " ")
		if len(results) != 18 {
			err = fmt.Errorf("port文件第%d行内容分割长度不为18,请确认内容是否为port文件", lineCount)
			return
		}
		id, err2 := strconv.Atoi(results[0])
		if err2 != nil {
			err = fmt.Errorf("port文件最后一行第一块内容转换数字出错:%v", err2)
			return
		}
		if maxPortId < id {
			maxPortId = id
		}
		if results[1] == "6" {
			for _, addIp := range Cfg.Kc521bs {
				if addIp == results[2] || addIp == results[3] {
					err = fmt.Errorf("检测到port文件的当前行:%d 已配置一个或者多个将要增加的IP,IP列表:%#v",
						lineCount, Cfg.Kc521bs)
					return
				}
			}
		}
		tempLines = append(tempLines, line)
	}
	//找到最后一行并根据portid，进行递增
	w := transform.NewWriter(newF, simplifiedchinese.GBK.NewEncoder())
	count := len(tempLines)
	for index, line := range tempLines {
		_, err = w.Write([]byte(line + "\n"))
		if err != nil {
			err = fmt.Errorf("写入port文件发生错误:%v", err)
			return
		}
		//已经到最后一行了，再添加3行给自研的IEC104
		if index == count-1 {
			results := strings.Split(line, " ")
			if len(results) != 18 {
				err = fmt.Errorf("port文件第%d行内容分割长度不为18,请确认内容是否为port文件", index+1)
				return
			}

			addPortIds = []int{maxPortId + 1, maxPortId + 2, maxPortId + 3}
			addLine1 := strings.Join([]string{strconv.Itoa(addPortIds[0]),
				"6", Cfg.Kc521bs[0], Cfg.Kc521bs[1], results[4], "6", "2404", "30", "0", "1", "3", "0", "6", "1", "0", "1", "0", "0"}, " ")
			addLine2 := strings.Join([]string{strconv.Itoa(addPortIds[1]),
				"6", Cfg.Kc521bs[2], Cfg.Kc521bs[3], results[4], "6", "2404", "30", "0", "1", "3", "0", "6", "1", "0", "1", "0", "0"}, " ")
			addLine3 := strings.Join([]string{strconv.Itoa(addPortIds[2]),
				"6", Cfg.Kc521bs[4], Cfg.Kc521bs[5], results[4], "6", "2404", "30", "0", "1", "3", "0", "6", "1", "0", "1", "0", "0"}, " ")

			_, err = w.Write([]byte(addLine1 + "\n"))
			if err != nil {
				err = fmt.Errorf("写入port line1文件发生错误:%v", err)
				return
			}
			_, err = w.Write([]byte(addLine2 + "\n"))
			if err != nil {
				err = fmt.Errorf("写入port line2文件发生错误:%v", err)
				return
			}
			_, err = w.Write([]byte(addLine3 + "\n"))
			if err != nil {
				err = fmt.Errorf("写入port line3文件发生错误:%v", err)
				return
			}
		}
	}
	return
}

func (s *FTPServer) handleDevice(devicePath, deviceBakPath string, addPortIds []int) (devIds []int, err error) {
	//读取文件，创建文件修改，删除旧文件
	if err = os.Rename(devicePath, deviceBakPath); err != nil {
		err = fmt.Errorf("重命名device文件[%s]错误:%v", deviceBakPath, err)
		return
	}
	newF, err := os.Create(devicePath)
	if err != nil {
		err = fmt.Errorf("创建新device文件错误:%v", err)
	}
	defer newF.Close()
	oldF, err := os.Open(deviceBakPath)
	if err != nil {
		err = fmt.Errorf("打开device文件:%s 失败：%v\n", deviceBakPath, err)
	}

	defer oldF.Close()
	rd := transform.NewReader(oldF, simplifiedchinese.GBK.NewDecoder())
	scan := bufio.NewScanner(rd)
	firstLine := true
	tempLines := make([]string, 0, 10)
	lineCount := 0
	maxDeviceId := 0
	for scan.Scan() {
		lineCount += 1
		line := scan.Text()
		if firstLine {
			tempLines = append(tempLines, line)
			firstLine = false
			continue
		}
		results := strings.Split(line, " ")
		if len(results) != 9 {
			err = fmt.Errorf("device文件第%d行内容分割长度不为9", lineCount)
			return
		}
		id, err2 := strconv.Atoi(results[0])
		if err2 != nil {
			err = fmt.Errorf("转换device文件第一行第一部分数字错误:%v", err2)
			return
		}
		if maxDeviceId < id {
			maxDeviceId = id
		}
		tempLines = append(tempLines, line)
	}
	w := transform.NewWriter(newF, simplifiedchinese.GBK.NewEncoder())
	for index, line := range tempLines {
		//处理第一行
		if index == 0 {
			results := strings.Split(line, " ")
			if len(results) != 4 {
				err = fmt.Errorf("device文件第一行应为4部分")
				return
			}
			deviceNum, err2 := strconv.Atoi(results[0])
			if err2 != nil {
				err = fmt.Errorf("转换device文件第一行第一部分数字错误:%v", err2)
				return
			}
			results[0] = strconv.Itoa(deviceNum + 3)
			_, err = w.Write([]byte(strings.Join(results, " ") + "\n"))
			if err != nil {
				err = fmt.Errorf("写入device文件发生错误:%v", err)
			}
			continue
		}
		//处理非第一行的内容
		w.Write([]byte(line + "\n"))

		//处理新增行
		if index == lineCount-1 {
			results := strings.Split(line, " ")
			if len(results) != 9 {
				err = fmt.Errorf("device文件其他行应为9部分")
				return
			}

			//再写其他行
			devIds = []int{maxDeviceId + 1, maxDeviceId + 2, maxDeviceId + 3}
			line1 := strings.Join([]string{strconv.Itoa(devIds[0]), strconv.Itoa(addPortIds[0]), "1", "0", "9", "n", "自研DCIM转发1", "0", "0"}, " ")
			line2 := strings.Join([]string{strconv.Itoa(devIds[1]), strconv.Itoa(addPortIds[1]), "1", "0", "9", "n", "自研DCIM转发2", "0", "0"}, " ")
			line3 := strings.Join([]string{strconv.Itoa(devIds[2]), strconv.Itoa(addPortIds[2]), "1", "0", "9", "n", "自研DCIM转发3", "0", "0"}, " ")
			w.Write([]byte(line1 + "\n"))
			w.Write([]byte(line2 + "\n"))
			w.Write([]byte(line3 + "\n"))
		}

	}
	return

}

func (s *FTPServer) UploadEditFiles() error {

	for _, file := range s.EditFiles {
		fullPath := path.Join(s.EditDir, file)
		f, err := os.Open(fullPath)
		if err != nil {
			return fmt.Errorf("文件:%s打开错误:%v", fullPath, err)
		}
		if err = s.ServerConn.Stor(file, f); err != nil {
			return fmt.Errorf("文件:%s上传错误:%v", fullPath, err)
		}
		f.Close()
		s.Infof("上文件:%s到ftp成功", file)
	}
	return nil

}

func (s *FTPServer) handleTrn(name, trnyxPath, trnBakPath string, deviceIds []int) (err error) {
	//读取文件，创建文件修改，删除旧文件
	if err = os.Rename(trnyxPath, trnBakPath); err != nil {
		err = fmt.Errorf("重命名%s文件[%s]错误:%v", name, trnBakPath, err)
		return
	}
	newF, err := os.Create(trnyxPath)
	if err != nil {
		err = fmt.Errorf("创建新%s文件错误:%v", name, err)
	}
	defer newF.Close()
	oldF, err := os.Open(trnBakPath)
	if err != nil {
		err = fmt.Errorf("打开%s文件:%s 失败：%v\n", name, trnBakPath, err)
	}

	defer oldF.Close()
	rd := transform.NewReader(oldF, simplifiedchinese.GBK.NewDecoder())
	scan := bufio.NewScanner(rd)
	firstLine := true
	tempLines := make([]string, 0, 10)
	needLines := make([]string, 0, 10)
	lineCount := 0
	var finded bool
	var findedId int
	for scan.Scan() {
		lineCount += 1
		line := scan.Text()
		if firstLine {
			tempLines = append(tempLines, line)
			firstLine = false
			continue
		}
		results := strings.Split(line, " ")
		id, err2 := strconv.Atoi(results[0])
		if err2 != nil {
			return fmt.Errorf("转换%s文件内容数字出错:%v", name, err2)
		}

		if findedId == id || !finded {
			findedId = id
			finded = true
			needLines = append(needLines, line)
		}

		tempLines = append(tempLines, line)
	}
	w := transform.NewWriter(newF, simplifiedchinese.GBK.NewEncoder())
	for index, line := range tempLines {
		//处理第一行
		if index == 0 {
			results := strings.Split(line, " ")
			if len(results) != 1 {
				err = fmt.Errorf("device文件第一行应为1部分")
				return
			}
			trnyxNum, err2 := strconv.Atoi(results[0])
			if err2 != nil {
				err = fmt.Errorf("转换%s文件第一行第一部分数字错误:%v", name, err2)
				return
			}
			results[0] = strconv.Itoa(trnyxNum + len(needLines)*3)
			_, err = w.Write([]byte(strings.Join(results, " ") + "\n"))
			if err != nil {
				err = fmt.Errorf("写入%s文件发生错误:%v", name, err)
			}
			continue
		}

		w.Write([]byte(line + "\n"))

		//到最后一行了进行新增
		if index == lineCount-1 {
			//替换needLine中每一行的设备ID
			var line1s = make([]string, 0, 10)
			var line2s = make([]string, 0, 10)
			var line3s = make([]string, 0, 10)
			for _, needLine := range needLines {
				results := strings.Split(needLine, " ")
				line1s = append(line1s, strings.Join(append([]string{strconv.Itoa(deviceIds[0])}, results[1:]...), " "))
				line2s = append(line2s, strings.Join(append([]string{strconv.Itoa(deviceIds[1])}, results[1:]...), " "))
				line3s = append(line3s, strings.Join(append([]string{strconv.Itoa(deviceIds[2])}, results[1:]...), " "))
			}
			lines := append(append(line1s, line2s...), line3s...)
			for _, lineStr := range lines {
				_, err = w.Write([]byte(lineStr + "\n"))
			}

		}

	}
	return

}
