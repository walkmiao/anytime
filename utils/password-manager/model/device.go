package model

import "time"

type Device struct {
	ID uint `gorm:"primaryKey"`

	Name     string
	IP       string `gorm:"uniqueIndex"`
	Port     string `gorm:"default:23"`
	Branch   string
	Location string
	Username string

	PasswordEnc string `gorm:"type:text"`
	ShadowHash  string `gorm:"type:text"`

	Status       int  `gorm:"default:1"`
	TelnetOnline bool `gorm:"default:false"`

	PasswordVersion int `gorm:"default:1"`

	LastPwdChangeAt *time.Time
	TelnetCheckedAt *time.Time

	Remark string

	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Device) TableName() string {
	return "devices"
}

type DeviceProgress struct {
	DeviceID     uint
	IP           string
	Stage        string
	Status       string
	ErrorMessage string
}

type PasswordChangeJob struct {
	GroupSize      int              `gorm:"-"`
	DeviceProgress []DeviceProgress `gorm:"-"`

	ID uint `gorm:"primaryKey"`

	JobName         string `gorm:"type:text"`
	Operator        string `gorm:"type:text"`
	Remark          string `gorm:"type:text"`
	Status          string `gorm:"type:text"`
	Reboot          bool
	TargetDeviceIDs string `gorm:"type:text"`
	SkippedCount    int
	UnknownCount    int
	TotalCount      int
	SuccessCount    int
	FailedCount     int
	ErrorMessage    string `gorm:"type:text"`
	StartedAt       *time.Time
	FinishedAt      *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type PasswordHistory struct {
	ID uint `gorm:"primaryKey"`

	Stage            string
	JobID            uint
	DeviceID         uint
	IP               string
	Username         string
	Operator         string `gorm:"type:text"`
	ActionIP         string `gorm:"type:text"`
	Remark           string `gorm:"type:text"`
	Action           string `gorm:"type:text"`
	Status           string `gorm:"type:text"`
	Reboot           bool
	SourceID         uint
	BeforePassword   string `gorm:"type:text"`
	AfterPassword    string `gorm:"type:text"`
	BeforeShadowHash string `gorm:"type:text"`
	AfterShadowHash  string `gorm:"type:text"`
	ErrorMessage     string `gorm:"type:text"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
	FinishedAt       *time.Time
}
