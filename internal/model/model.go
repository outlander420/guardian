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
	DeviceCount   int `json:"device_count"`
	AICount       int `json:"ai_count"`
	RiskyCount    int `json:"risky_count"`
	InfoCount     int `json:"info_count"`
	ExposureCount int `json:"exposure_count"`
}

// Exposure is one thing the internet can (or may) reach on the local network.
type Exposure struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Why             string   `json:"why"`
	Severity        string   `json:"severity"`
	Status          string   `json:"status"`
	DeviceName      string   `json:"device_name"`
	DeviceIP        string   `json:"device_ip"`
	ServiceName     string   `json:"service_name,omitempty"`
	PlainService    string   `json:"plain_service,omitempty"`
	InternalPort    int      `json:"internal_port"`
	ExternalPort    int      `json:"external_port"`
	Protocol        string   `json:"protocol"`
	RemoteHost      string   `json:"remote_host,omitempty"`
	GatewayLocation string   `json:"gateway_location,omitempty"`
	Evidence        string   `json:"evidence"`
	Tech            TechInfo `json:"tech"`
	Fixable         bool     `json:"fixable"`
	Steps           []string `json:"steps,omitempty"`
}

// Action is one thing Guardian did to fix (or undo) an exposure.
type Action struct {
	ID             string    `json:"id"`
	ExposureID     string    `json:"exposure_id"`
	Subject        string    `json:"subject"`
	Title          string    `json:"title"`
	Detail         string    `json:"detail"`
	Status         string    `json:"status"`
	Verified       bool      `json:"verified"`
	Deleted        bool      `json:"deleted,omitempty"`
	Method         string    `json:"method"`
	At             time.Time `json:"at"`
	Router         string    `json:"router,omitempty"`
	RouterLocation string    `json:"router_location,omitempty"`
	ExternalPort   int       `json:"external_port,omitempty"`
	InternalPort   int       `json:"internal_port,omitempty"`
	Protocol       string    `json:"protocol,omitempty"`
	InternalClient string    `json:"internal_client,omitempty"`
	RemoteHost     string    `json:"remote_host,omitempty"`
	Description    string    `json:"description,omitempty"`
	LeaseDuration  int       `json:"lease_duration,omitempty"`
	Error          string    `json:"error,omitempty"`
	Revision       uint64    `json:"revision,omitempty"`
	UndoneAt       time.Time `json:"undone_at,omitempty"`
	Exposure       *Exposure `json:"exposure,omitempty"`
}

// ExternalCheck reports whether the outside reachability probe ran.
type ExternalCheck struct {
	Status       string `json:"status"`
	PublicIP     string `json:"public_ip,omitempty"`
	CheckedPorts []int  `json:"checked_ports,omitempty"`
	CheckedAt    string `json:"checked_at,omitempty"`
	Note         string `json:"note,omitempty"`
}

// RouterCheckIncomplete records that a router's mapping list or discovery
// could not be fully read during a check.

// Notification is one plain-language alert from keep-watch mode.
type Notification struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	Title   string    `json:"title"`
	Message string    `json:"message"`
	Tone    string    `json:"tone"`
}

// WatchStatus is the current state of keep-watch mode.
type WatchStatus struct {
	Running         bool           `json:"running"`
	IntervalSeconds int            `json:"interval_seconds"`
	AutoFix         bool           `json:"auto_fix"`
	LastChecked     string         `json:"last_checked,omitempty"`
	NextCheck       string         `json:"next_check,omitempty"`
	Checks          int            `json:"checks"`
	Notifications   []Notification `json:"notifications"`
}

// Result is the complete output of one scan.
type Result struct {
	ScannedAt             time.Time     `json:"scanned_at"`
	DurationMS            int64         `json:"duration_ms"`
	Network               Network       `json:"network"`
	Devices               []Device      `json:"devices"`
	Exposures             []Exposure    `json:"exposures"`
	ExternalCheck         ExternalCheck `json:"external_check"`
	Summary               Summary       `json:"summary"`
	RouterCheckIncomplete bool          `json:"router_check_incomplete,omitempty"`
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

// Exposure status values.
const (
	ExposureConfirmed = "confirmed"
	ExposureSuspected = "suspected"
)

// External check status values.
const (
	CheckChecked       = "checked"
	CheckPartial       = "partial"
	CheckNotConfigured = "not_configured"
	CheckError         = "error"
)

// Action status values.
const (
	ActionFixed      = "fixed"
	ActionUnverified = "unverified"
	ActionFailed     = "failed"
	ActionUndone     = "undone"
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
	if r.Exposures == nil {
		r.Exposures = []Exposure{}
	}
	for i := range r.Exposures {
		if r.Exposures[i].Steps == nil {
			r.Exposures[i].Steps = []string{}
		}
	}
	if r.ExternalCheck.Status == "" {
		r.ExternalCheck.Status = CheckNotConfigured
	}
	for i := range r.Exposures {
		if r.Exposures[i].Protocol == "" {
			r.Exposures[i].Protocol = "tcp"
		}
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
	r.Summary.ExposureCount = len(r.Exposures)
}
