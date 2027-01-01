package discover

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"guardian/internal/model"
)

// ServiceSpec describes how to recognise one service on one port.
type ServiceSpec struct {
	Name       string
	Port       int
	Category   string
	Risk       string
	PlainTitle string
	Why        string
	// Detect returns evidence and tech details when the service is present.
	Detect func(ctx context.Context, p Prober, ip string, port int) (evidence string, tech model.TechInfo, ok bool)
}

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

func htmlTitle(body string) string {
	m := titleRe.FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func jsonObject(body string) (map[string]any, bool) {
	var obj map[string]any
	if err := json.Unmarshal([]byte(body), &obj); err != nil {
		return nil, false
	}
	return obj, true
}

func hasJSONKey(body, key string) bool {
	obj, ok := jsonObject(body)
	if !ok {
		return false
	}
	_, exists := obj[key]
	return exists
}

func containsAnyFold(s string, needles ...string) bool {
	lower := strings.ToLower(s)
	for _, n := range needles {
		if strings.Contains(lower, strings.ToLower(n)) {
			return true
		}
	}
	return false
}

func aiSpecs(openclawPorts []int) []ServiceSpec {
	specs := []ServiceSpec{
		{
			Name: "Ollama", Port: 11434, Category: model.CategoryAI, Risk: model.RiskHigh,
			PlainTitle: "AI server (Ollama)",
			Why:        "This computer is running an AI service that can answer questions and use your files.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				resp, err := p.HTTP(ctx, ip, port, "/api/tags")
				if err != nil || resp.Status != http.StatusOK || !hasJSONKey(resp.Body, "models") {
					return "", model.TechInfo{}, false
				}
				return "GET /api/tags returned a model list", model.TechInfo{Banner: "HTTP 200", Path: "/api/tags"}, true
			},
		},
		{
			Name: "Open WebUI", Port: 3000, Category: model.CategoryAI, Risk: model.RiskHigh,
			PlainTitle: "AI chat server (Open WebUI)",
			Why:        "This computer is running an AI chat service that can use your files and accounts.",
			Detect:     detectOpenWebUI,
		},
		{
			Name: "Open WebUI", Port: 8080, Category: model.CategoryAI, Risk: model.RiskHigh,
			PlainTitle: "AI chat server (Open WebUI)",
			Why:        "This computer is running an AI chat service that can use your files and accounts.",
			Detect:     detectOpenWebUI,
		},
		{
			Name: "LiteLLM", Port: 4000, Category: model.CategoryAI, Risk: model.RiskHigh,
			PlainTitle: "AI gateway (LiteLLM)",
			Why:        "This computer is running an AI gateway that can reach your AI models.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				resp, err := p.HTTP(ctx, ip, port, "/health/liveliness")
				if err != nil || resp.Status != http.StatusOK || !containsAnyFold(resp.Body, "alive") {
					return "", model.TechInfo{}, false
				}
				return "GET /health/liveliness answered", model.TechInfo{Banner: "HTTP 200", Path: "/health/liveliness"}, true
			},
		},
		{
			Name: "Jupyter", Port: 8888, Category: model.CategoryAI, Risk: model.RiskHigh,
			PlainTitle: "Notebook server (Jupyter)",
			Why:        "This computer is running a notebook server that can run code and read your files.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				resp, err := p.HTTP(ctx, ip, port, "/api")
				if err != nil || resp.Status != http.StatusOK || !hasJSONKey(resp.Body, "version") {
					return "", model.TechInfo{}, false
				}
				return "GET /api returned a version", model.TechInfo{Banner: "HTTP 200", Path: "/api"}, true
			},
		},
		{
			Name: "ComfyUI", Port: 8188, Category: model.CategoryAI, Risk: model.RiskHigh,
			PlainTitle: "AI image server (ComfyUI)",
			Why:        "This computer is running an AI image service that uses your computer's power.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				resp, err := p.HTTP(ctx, ip, port, "/system_stats")
				if err != nil || resp.Status != http.StatusOK {
					return "", model.TechInfo{}, false
				}
				if !hasJSONKey(resp.Body, "system") && !hasJSONKey(resp.Body, "devices") {
					return "", model.TechInfo{}, false
				}
				return "GET /system_stats answered", model.TechInfo{Banner: "HTTP 200", Path: "/system_stats"}, true
			},
		},
		{
			Name: "LM Studio", Port: 1234, Category: model.CategoryAI, Risk: model.RiskHigh,
			PlainTitle: "AI server (LM Studio)",
			Why:        "This computer is running a local AI model server that can answer requests over the network.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				resp, err := p.HTTP(ctx, ip, port, "/v1/models")
				if err != nil || resp.Status != http.StatusOK || !hasJSONKey(resp.Body, "data") {
					return "", model.TechInfo{}, false
				}
				return "GET /v1/models returned a model list", model.TechInfo{Banner: "HTTP 200", Path: "/v1/models"}, true
			},
		},
	}
	for _, port := range openclawPorts {
		port := port
		specs = append(specs, ServiceSpec{
			Name: "OpenClaw", Port: port, Category: model.CategoryAI, Risk: model.RiskHigh,
			PlainTitle: "AI agent gateway (OpenClaw)",
			Why:        "This computer is running an AI agent gateway that can act on your behalf.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				resp, err := p.HTTP(ctx, ip, port, "/")
				if err != nil || resp.Status != http.StatusOK || !containsAnyFold(resp.Body, "openclaw") {
					return "", model.TechInfo{}, false
				}
				return "Page mentions OpenClaw", model.TechInfo{Banner: "HTTP 200", Path: "/"}, true
			},
		})
	}
	return specs
}

func detectOpenWebUI(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
	resp, err := p.HTTP(ctx, ip, port, "/")
	if err != nil || resp.Status != http.StatusOK || !containsAnyFold(resp.Body, "open webui") {
		return "", model.TechInfo{}, false
	}
	return "Page mentions Open WebUI", model.TechInfo{Banner: "HTTP 200", Path: "/"}, true
}

var adminPageKeywords = []string{
	"ipcam", "ip camera", "synology", "qnap", "hikvision",
	"dahua", "tp-link", "netgear", "d-link", "tenda", "zyxel", "mikrotik",
	"openwrt", "luci", "diskstation",
}

// adminWordRe matches short/ambiguous keywords only on word boundaries so
// ordinary English words like "bananas" or "personas" never match "nas".
var adminWordRe = regexp.MustCompile(`(?i)\b(?:camera|router|nas)\b`)

func detectAdminHTTP(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
	resp, err := p.HTTP(ctx, ip, port, "/")
	if err != nil {
		return "", model.TechInfo{}, false
	}
	if resp.Status != http.StatusOK && resp.Status != http.StatusUnauthorized && resp.Status != http.StatusForbidden {
		return "", model.TechInfo{}, false
	}
	// Never treat known AI app pages on shared ports (8080) as admin pages.
	if containsAnyFold(resp.Body, "open webui", "ollama", "litellm", "jupyter", "comfyui", "openclaw") {
		return "", model.TechInfo{}, false
	}
	if auth := resp.Headers.Get("WWW-Authenticate"); (resp.Status == http.StatusUnauthorized || resp.Status == http.StatusForbidden) && containsAnyFold(auth, "basic") {
		return "Login prompt (Basic auth)", model.TechInfo{Banner: "HTTP " + httpStatus(resp.Status), Path: "/"}, true
	}
	title := htmlTitle(resp.Body)
	// Match page titles only, not full body copy that may mention "camera",
	// "router" or "NAS" incidentally (e.g. a blog or dashboard).
	if containsAnyFold(title, adminPageKeywords...) || adminWordRe.MatchString(title) {
		tech := model.TechInfo{Banner: "HTTP " + httpStatus(resp.Status), Path: "/"}
		if title != "" {
			tech.Extra = map[string]string{"Page title": title}
		}
		return "Page looks like a device control page", tech, true
	}
	return "", model.TechInfo{}, false
}

func httpStatus(code int) string {
	switch code {
	case http.StatusOK:
		return "200"
	case http.StatusUnauthorized:
		return "401"
	case http.StatusForbidden:
		return "403"
	default:
		return "response"
	}
}

func riskyAndInfoSpecs() []ServiceSpec {
	return []ServiceSpec{
		{
			Name: "RTSP camera", Port: 554, Category: model.CategoryRisky, Risk: model.RiskHigh,
			PlainTitle: "Camera stream",
			Why:        "Cameras often have weak passwords, so a stream that is reachable from the internet can be watched by strangers.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				req := "OPTIONS rtsp://" + ip + "/ RTSP/1.0\r\nCSeq: 1\r\n\r\n"
				banner, err := p.TCP(ctx, ip, port, req)
				if err != nil || !strings.Contains(banner, "RTSP/") {
					return "", model.TechInfo{}, false
				}
				return "Camera stream answered", model.TechInfo{Banner: firstLine(banner)}, true
			},
		},
		{
			Name: "Telnet", Port: 23, Category: model.CategoryRisky, Risk: model.RiskHigh,
			PlainTitle: "Old remote login (Telnet)",
			Why:        "Telnet is an old way to control a device and it is not secure.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				ok, err := p.Open(ctx, ip, port)
				if err != nil || !ok {
					return "", model.TechInfo{}, false
				}
				return "Telnet is switched on", model.TechInfo{}, true
			},
		},
		{
			Name: "FTP", Port: 21, Category: model.CategoryRisky, Risk: model.RiskMedium,
			PlainTitle: "File sharing (FTP)",
			Why:        "FTP moves files to and from this device without modern protection.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				banner, err := p.TCP(ctx, ip, port, "")
				if err != nil {
					return "", model.TechInfo{}, false
				}
				if strings.HasPrefix(strings.TrimSpace(banner), "220") {
					return "File sharing answered", model.TechInfo{Banner: firstLine(banner)}, true
				}
				ok, oerr := p.Open(ctx, ip, port)
				if oerr == nil && ok {
					return "FTP port is open", model.TechInfo{}, true
				}
				return "", model.TechInfo{}, false
			},
		},
		{
			Name: "SMB", Port: 445, Category: model.CategoryRisky, Risk: model.RiskMedium,
			PlainTitle: "File sharing (SMB)",
			Why:        "This device shares files on the network. It should not be reachable from the internet.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				ok, err := p.Open(ctx, ip, port)
				if err != nil || !ok {
					return "", model.TechInfo{}, false
				}
				return "File sharing is switched on", model.TechInfo{}, true
			},
		},
		{
			Name: "Device admin page", Port: 80, Category: model.CategoryRisky, Risk: model.RiskMedium,
			PlainTitle: "Device control page",
			Why:        "This looks like a control page for a device. If it can be reached from the internet, someone could try to log in.",
			Detect:     detectAdminHTTP,
		},
		{
			Name: "Device admin page", Port: 8000, Category: model.CategoryRisky, Risk: model.RiskMedium,
			PlainTitle: "Device control page",
			Why:        "This looks like a control page for a device. If it can be reached from the internet, someone could try to log in.",
			Detect:     detectAdminHTTP,
		},
		{
			Name: "Device admin page", Port: 8080, Category: model.CategoryRisky, Risk: model.RiskMedium,
			PlainTitle: "Device control page",
			Why:        "This looks like a control page for a device. If it can be reached from the internet, someone could try to log in.",
			Detect:     detectAdminHTTP,
		},
		{
			Name: "Home Assistant", Port: 8123, Category: model.CategoryRisky, Risk: model.RiskHigh,
			PlainTitle: "Smart home hub (Home Assistant)",
			Why:        "This device controls lights, locks or sensors in your home and should not be open to strangers.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				resp, err := p.HTTP(ctx, ip, port, "/")
				if err != nil || resp.Status != http.StatusOK || !containsAnyFold(resp.Body, "home assistant") {
					return "", model.TechInfo{}, false
				}
				return "Page mentions Home Assistant", model.TechInfo{Banner: "HTTP 200", Path: "/"}, true
			},
		},
		{
			Name: "RDP", Port: 3389, Category: model.CategoryRisky, Risk: model.RiskHigh,
			PlainTitle: "Remote desktop (RDP)",
			Why:        "Remote desktop lets someone control this computer's screen. If reachable from the internet it is a frequent target.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				ok, err := p.Open(ctx, ip, port)
				if err != nil || !ok {
					return "", model.TechInfo{}, false
				}
				return "Remote desktop is switched on", model.TechInfo{}, true
			},
		},
		{
			Name: "VNC", Port: 5900, Category: model.CategoryRisky, Risk: model.RiskHigh,
			PlainTitle: "Screen sharing (VNC)",
			Why:        "Screen sharing lets someone view and control this device. It should not be reachable from the internet.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				banner, err := p.TCP(ctx, ip, port, "")
				if err != nil || !strings.HasPrefix(banner, "RFB ") {
					return "", model.TechInfo{}, false
				}
				return "Screen sharing answered", model.TechInfo{Banner: firstLine(banner)}, true
			},
		},
		{
			Name: "Redis", Port: 6379, Category: model.CategoryRisky, Risk: model.RiskHigh,
			PlainTitle: "Database (Redis)",
			Why:        "This device is running an in-memory database that should stay private to your network.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				banner, err := p.TCP(ctx, ip, port, "PING\r\n")
				if err != nil {
					return "", model.TechInfo{}, false
				}
				if strings.HasPrefix(banner, "+PONG") || strings.Contains(banner, "NOAUTH") {
					return "Redis database answered", model.TechInfo{Banner: firstLine(banner)}, true
				}
				return "", model.TechInfo{}, false
			},
		},
		{
			Name: "SSH", Port: 22, Category: model.CategoryInfo, Risk: model.RiskLow,
			PlainTitle: "Remote login (SSH)",
			Why:        "Remote login is switched on for this device. That is normal for computers you set up.",
			Detect: func(ctx context.Context, p Prober, ip string, port int) (string, model.TechInfo, bool) {
				ok, err := p.Open(ctx, ip, port)
				if err != nil || !ok {
					return "", model.TechInfo{}, false
				}
				return "SSH is switched on", model.TechInfo{}, true
			},
		},
	}
}

// BuildSpecs returns all service specs, AI specs first so specific
// fingerprints win over generic admin-page detection on shared ports.
func BuildSpecs(openclawPorts []int) []ServiceSpec {
	return append(aiSpecs(openclawPorts), riskyAndInfoSpecs()...)
}
