// Package model holds the JSON contract shared by the scanner, the local
// API and the embedded UI.
package model

import "time"

// Network describes the local network the scan ran on.
type Network struct {
	Interface string `json:"interface"`
	LocalIP   string `json:"local_ip"`
	Gateway   string `json:"gateway"`
	PublicIP  string `json:"public_ip"`
}

// TechInfo is hidden behind "Show technical details" in the UI.
type TechInfo struct {
	Banner string            `json:"banner,omitempty"`
	Path   string            `json:"path,omitempty"`
	Extra  map[string]string `json:"extra,omitempty"`
}

// Service is one thing running on a device.
type Service struct {
	Port       int      `json:"port"`
	Protocol   string   `json:"protocol"`
	Name       string   `json:"name"`
	PlainTitle string   `json:"plain_title"`
	Category   string   `json:"category"`
	Why        string   `json:"why"`
	Risk       string   `json:"risk"`
	Evidence   string   `json:"evidence"`
	Tech       TechInfo `json:"tech"`
}

// Device is one thing found on the local network.
type Device struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`
	IP       string    `json:"ip"`
	MAC      string    `json:"mac"`
	Vendor   string    `json:"vendor"`
	IsSelf   bool      `json:"is_self"`
	Services []Service `json:"services"`
}

// Summary holds the headline counts shown above the device list.
type Summary struct {
	DeviceCount int `json:"device_count"`
	AICount     int `json:"ai_count"`
	RiskyCount  int `json:"risky_count"`
	InfoCount   int `json:"info_count"`
}

// Result is the complete output of one scan.
type Result struct {
	ScannedAt  time.Time `json:"scanned_at"`
	DurationMS int64     `json:"duration_ms"`
	Network    Network   `json:"network"`
	Devices    []Device  `json:"devices"`
	Summary    Summary   `json:"summary"`
}

// Progress is one plain-language progress update during a scan.
type Progress struct {
	Step  int    `json:"step"`
	Total int    `json:"total"`
	Label string `json:"label"`
}

// ScanState is the polling response for a scan.
type ScanState struct {
	ID       string    `json:"scan_id,omitempty"`
	Status   string    `json:"status"`
	Progress *Progress `json:"progress,omitempty"`
	Result   *Result   `json:"result"`
	Error    string    `json:"error,omitempty"`
}

// Category values.
const (
	CategoryAI    = "ai"
	CategoryRisky = "risky"
	CategoryInfo  = "info"
)

// Risk values.
const (
	RiskHigh   = "high"
	RiskMedium = "medium"
	RiskLow    = "low"
)

// Summarize counts devices and services by category.
func Summarize(devices []Device) Summary {
	s := Summary{DeviceCount: len(devices)}
	for _, d := range devices {
		for _, svc := range d.Services {
			switch svc.Category {
			case CategoryAI:
				s.AICount++
			case CategoryRisky:
				s.RiskyCount++
			default:
				s.InfoCount++
			}
		}
	}
	return s
}

// Normalize makes slices non-nil so JSON renders [] instead of null.
func Normalize(r *Result) {
	if r.Devices == nil {
		r.Devices = []Device{}
	}
	for i := range r.Devices {
		if r.Devices[i].Services == nil {
			r.Devices[i].Services = []Service{}
		}
		for j := range r.Devices[i].Services {
			if r.Devices[i].Services[j].Protocol == "" {
				r.Devices[i].Services[j].Protocol = "tcp"
			}
		}
	}
	r.Summary = Summarize(r.Devices)
}
