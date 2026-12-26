// Package audit checks what the internet can reach on the local network and
// turns the result into plain-language problem cards.
package audit

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// PortMapping is one UPnP IGD port-forwarding entry.
type PortMapping struct {
	ExternalPort   int
	Protocol       string
	InternalPort   int
	InternalClient string
	RemoteHost     string
	Description    string
	Enabled        bool
	LeaseDuration  int
}

// Gateway is a router that can list, remove and restore port-forwarding entries.
type Gateway interface {
	Name() string
	ExternalIP(ctx context.Context) (string, error)
	Mappings(ctx context.Context) ([]PortMapping, error)
	DeleteMapping(ctx context.Context, protocol string, externalPort int, remoteHost string) error
	AddMapping(ctx context.Context, m PortMapping) error
}

// UPnPError is a SOAP fault returned by a router.
type UPnPError struct {
	Code        int
	Description string
}

func (e *UPnPError) Error() string {
	return fmt.Sprintf("router error %d: %s", e.Code, e.Description)
}

// UPnPGateway is an InternetGatewayDevice reachable over UPnP SOAP.
type UPnPGateway struct {
	Location     string
	FriendlyName string
	ModelName    string
	ServiceType  string
	ControlURL   string
	HTTP         *http.Client
}

// Name returns a human-friendly router name.
func (g *UPnPGateway) Name() string {
	if g.FriendlyName != "" {
		return g.FriendlyName
	}
	if g.ModelName != "" {
		return g.ModelName
	}
	return "Router"
}

func (g *UPnPGateway) httpClient() *http.Client {
	if g.HTTP != nil {
		return g.HTTP
	}
	return &http.Client{
		Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

type descService struct {
	ServiceType string `xml:"serviceType"`
	ControlURL  string `xml:"controlURL"`
}

type descDevice struct {
	FriendlyName string `xml:"friendlyName"`
	ModelName    string `xml:"modelName"`
	ServiceList  struct {
		Services []descService `xml:"service"`
	} `xml:"serviceList"`
	DeviceList struct {
		Devices []descDevice `xml:"device"`
	} `xml:"deviceList"`
}

type descRoot struct {
	Device descDevice `xml:"device"`
}

// findWANService walks the device tree for a WANIPConnection or
// WANPPPConnection service, preferring WANIPConnection.
func findWANService(d descDevice) (descService, bool) {
	var found []descService
	var walk func(dev descDevice)
	walk = func(dev descDevice) {
		for _, svc := range dev.ServiceList.Services {
			if strings.Contains(svc.ServiceType, "WANIPConnection") || strings.Contains(svc.ServiceType, "WANPPPConnection") {
				found = append(found, svc)
			}
		}
		for _, child := range dev.DeviceList.Devices {
			walk(child)
		}
	}
	walk(d)
	if len(found) == 0 {
		return descService{}, false
	}
	for _, svc := range found {
		if strings.Contains(svc.ServiceType, "WANIPConnection") {
			return svc, true
		}
	}
	return found[0], true
}

// ParseDeviceDescription extracts the WAN connection service from a UPnP
// device description XML document served at location.
func ParseDeviceDescription(location string, body []byte) (*UPnPGateway, error) {
	var root descRoot
	if err := xml.Unmarshal(body, &root); err != nil {
		return nil, fmt.Errorf("parse device description: %w", err)
	}
	svc, ok := findWANService(root.Device)
	if !ok || svc.ControlURL == "" {
		return nil, errors.New("router does not expose a UPnP port-forwarding service")
	}
	base, err := url.Parse(location)
	if err != nil {
		return nil, fmt.Errorf("invalid router address: %w", err)
	}
	ref, err := url.Parse(svc.ControlURL)
	if err != nil {
		return nil, fmt.Errorf("invalid control address: %w", err)
	}
	return &UPnPGateway{
		Location:     location,
		FriendlyName: strings.TrimSpace(root.Device.FriendlyName),
		ModelName:    strings.TrimSpace(root.Device.ModelName),
		ServiceType:  strings.TrimSpace(svc.ServiceType),
		ControlURL:   base.ResolveReference(ref).String(),
	}, nil
}

// OpenGateway fetches and parses the device description at location.
// Only plain-http locations that resolve to a private, link-local or loopback
// IPv4 address are opened, the resolved IP is pinned for subsequent SOAP calls
// (preventing DNS rebinding), and redirects are refused.
func OpenGateway(ctx context.Context, location string, client *http.Client) (*UPnPGateway, error) {
	u, pinnedIP, err := validateAndResolveRouterURL(ctx, location)
	if err != nil {
		return nil, err
	}
	var hc http.Client
	if client != nil {
		hc = *client
	} else {
		hc = http.Client{
			Timeout:   3 * time.Second,
			Transport: pinnedTransport(u.Hostname(), pinnedIP),
		}
	}
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Guardian-LAN-Check/0.1")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("router description returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return nil, err
	}
	gw, err := ParseDeviceDescription(u.String(), body)
	if err != nil {
		return nil, err
	}
	// Validate the resolved ControlURL as well so a malicious LAN device
	// cannot point SOAP POST requests at an external or metadata host.
	ctrlURL, ctrlIP, err := validateAndResolveRouterURL(ctx, gw.ControlURL)
	if err != nil {
		return nil, fmt.Errorf("invalid router control address: %w", err)
	}
	if client == nil {
		hc.Transport = pinnedTransport(ctrlURL.Hostname(), ctrlIP)
	}
	gw.HTTP = &hc
	return gw, nil
}

func pinnedTransport(hostname string, ip net.IP) *http.Transport {
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	return &http.Transport{
		DisableKeepAlives: true,
		Proxy:             nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if strings.EqualFold(host, hostname) && ip != nil {
				return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			}
			return dialer.DialContext(ctx, network, addr)
		},
	}
}

// validateLocationURL enforces plain HTTP and a link-local, private or
// loopback IPv4 destination (literal or resolved) before any router request.
func validateLocationURL(ctx context.Context, raw string) (*url.URL, error) {
	u, _, err := validateAndResolveRouterURL(ctx, raw)
	return u, err
}

func validateAndResolveRouterURL(ctx context.Context, raw string) (*url.URL, net.IP, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, nil, fmt.Errorf("invalid router address: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "http") {
		return nil, nil, errors.New("router address must use plain http")
	}
	if u.User != nil {
		return nil, nil, errors.New("router address must not include credentials")
	}
	host := u.Hostname()
	if host == "" {
		return nil, nil, errors.New("router address is missing a host")
	}
	if ip := net.ParseIP(host); ip != nil {
		if !allowedRouterIP(ip) {
			return nil, nil, errors.New("router address must be a private or link-local IPv4 address")
		}
		return u, ip, nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, nil, fmt.Errorf("router address did not resolve: %w", err)
	}
	if len(addrs) == 0 {
		return nil, nil, errors.New("router address did not resolve")
	}
	for _, addr := range addrs {
		if !allowedRouterIP(addr.IP) {
			return nil, nil, errors.New("router address must resolve to a private or link-local IPv4 address")
		}
	}
	return u, addrs[0].IP, nil
}

var cloudMetadataIP = net.IPv4(169, 254, 169, 254)

func allowedRouterIP(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil {
		if v4.Equal(cloudMetadataIP) {
			return false
		}
		return v4.IsPrivate() || v4.IsLinkLocalUnicast() || v4.IsLoopback()
	}
	return ip.Equal(net.IPv6loopback)
}

func (g *UPnPGateway) soap(ctx context.Context, action, args string) (string, error) {
	envelope := fmt.Sprintf(
		`<?xml version="1.0"?>`+
			`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">`+
			`<s:Body><u:%s xmlns:u="%s">%s</u:%s></s:Body></s:Envelope>`,
		action, html.EscapeString(g.ServiceType), args, action,
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.ControlURL, strings.NewReader(envelope))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", `"`+g.ServiceType+"#"+action+`"`)
	resp, err := g.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return "", err
	}
	text := string(body)
	if resp.StatusCode != http.StatusOK {
		code := xmlField(text, "errorCode")
		desc := xmlField(text, "errorDescription")
		if n, convErr := strconv.Atoi(code); convErr == nil {
			return "", &UPnPError{Code: n, Description: desc}
		}
		return "", fmt.Errorf("router returned HTTP %d for %s", resp.StatusCode, action)
	}
	return text, nil
}

// xmlField extracts the text content of the first XML element whose local
// name matches tag (ignoring namespace prefixes and element attributes).
func xmlField(body, tag string) string {
	dec := xml.NewDecoder(strings.NewReader(body))
	dec.Strict = false
	for {
		tok, err := dec.Token()
		if err != nil {
			return ""
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != tag {
			continue
		}
		var value string
		if err := dec.DecodeElement(&value, &se); err != nil {
			return ""
		}
		return strings.TrimSpace(value)
	}
}

func parseUPnPBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "0", "false", "no":
		return false
	default:
		return true
	}
}

// ExternalIP asks the router for its WAN address.
func (g *UPnPGateway) ExternalIP(ctx context.Context) (string, error) {
	body, err := g.soap(ctx, "GetExternalIPAddress", "")
	if err != nil {
		return "", err
	}
	ip := xmlField(body, "NewExternalIPAddress")
	if net.ParseIP(ip) == nil {
		return "", errors.New("router returned an invalid external address")
	}
	return ip, nil
}

// Mappings lists the router's port-forwarding entries by walking
// GetGenericPortMappingEntry until the router reports the end of the list.
func (g *UPnPGateway) Mappings(ctx context.Context) ([]PortMapping, error) {
	var out []PortMapping
	malformed := 0
	for index := 0; index < 128; index++ {
		body, err := g.soap(ctx, "GetGenericPortMappingEntry",
			fmt.Sprintf("<NewPortMappingIndex>%d</NewPortMappingIndex>", index))
		if err != nil {
			var upnpErr *UPnPError
			if errors.As(err, &upnpErr) && (upnpErr.Code == 713 || upnpErr.Code == 714) {
				break
			}
			if index == 0 {
				return nil, err
			}
			return out, err
		}
		extPort, err1 := strconv.Atoi(xmlField(body, "NewExternalPort"))
		intPort, err2 := strconv.Atoi(xmlField(body, "NewInternalPort"))
		client := xmlField(body, "NewInternalClient")
		protocol := strings.ToLower(xmlField(body, "NewProtocol"))
		if err1 != nil || err2 != nil || client == "" || protocol == "" {
			malformed++
			if malformed >= 3 {
				break
			}
			continue
		}
		enabled := parseUPnPBool(xmlField(body, "NewEnabled"))
		lease, _ := strconv.Atoi(xmlField(body, "NewLeaseDuration"))
		out = append(out, PortMapping{
			ExternalPort:   extPort,
			Protocol:       protocol,
			InternalPort:   intPort,
			InternalClient: client,
			RemoteHost:     xmlField(body, "NewRemoteHost"),
			Description:    xmlField(body, "NewDescription"),
			Enabled:        enabled,
			LeaseDuration:  lease,
		})
	}
	return out, nil
}

// DeleteMapping removes one port-forwarding entry (used by Fix it for me).
func (g *UPnPGateway) DeleteMapping(ctx context.Context, protocol string, externalPort int, remoteHost string) error {
	args := fmt.Sprintf(
		"<NewRemoteHost>%s</NewRemoteHost><NewExternalPort>%d</NewExternalPort><NewProtocol>%s</NewProtocol>",
		html.EscapeString(remoteHost), externalPort, strings.ToUpper(protocol),
	)
	_, err := g.soap(ctx, "DeletePortMapping", args)
	return err
}

// AddMapping restores a port-forwarding entry (used by Undo).
func (g *UPnPGateway) AddMapping(ctx context.Context, m PortMapping) error {
	protocol := strings.ToUpper(m.Protocol)
	if protocol != "UDP" {
		protocol = "TCP"
	}
	lease := m.LeaseDuration
	if lease < 0 {
		lease = 0
	}
	args := fmt.Sprintf(
		"<NewRemoteHost>%s</NewRemoteHost><NewExternalPort>%d</NewExternalPort>"+
			"<NewProtocol>%s</NewProtocol><NewInternalPort>%d</NewInternalPort>"+
			"<NewInternalClient>%s</NewInternalClient><NewEnabled>1</NewEnabled>"+
			"<NewPortMappingDescription>%s</NewPortMappingDescription>"+
			"<NewLeaseDuration>%d</NewLeaseDuration>",
		html.EscapeString(m.RemoteHost), m.ExternalPort, protocol, m.InternalPort,
		html.EscapeString(m.InternalClient), html.EscapeString(m.Description), lease,
	)
	_, err := g.soap(ctx, "AddPortMapping", args)
	return err
}

// SSDPResponse is one reply to an SSDP M-SEARCH.
type SSDPResponse struct {
	Location string
	ST       string
	USN      string
}

// ParseSSDPResponse parses an SSDP reply. It returns false when the message
// is not a 200 reply with a LOCATION header.
func ParseSSDPResponse(raw string) (SSDPResponse, bool) {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	if len(lines) == 0 || !strings.Contains(lines[0], " 200 ") {
		return SSDPResponse{}, false
	}
	var resp SSDPResponse
	for _, line := range lines[1:] {
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(line[:idx]))
		val := strings.TrimSpace(line[idx+1:])
		switch key {
		case "LOCATION":
			resp.Location = val
		case "ST":
			resp.ST = val
		case "USN":
			resp.USN = val
		}
	}
	if resp.Location == "" {
		return SSDPResponse{}, false
	}
	return resp, true
}

func isGatewayResponse(resp SSDPResponse) bool {
	haystack := strings.ToLower(resp.ST + " " + resp.USN)
	return strings.Contains(haystack, "internetgatewaydevice") ||
		strings.Contains(haystack, "wanipconnection") ||
		strings.Contains(haystack, "wanpppconnection")
}

var ssdpSearchTargets = []string{
	"urn:schemas-upnp-org:device:InternetGatewayDevice:1",
	"urn:schemas-upnp-org:device:InternetGatewayDevice:2",
}

func preferredLANIPv4() net.IP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var best net.IP
	bestScore := -1
	var routeIP net.IP
	if conn, err := net.DialTimeout("udp4", "1.1.1.1:80", 150*time.Millisecond); err == nil {
		if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			routeIP = addr.IP.To4()
		}
		_ = conn.Close()
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		lower := strings.ToLower(iface.Name)
		virtual := false
		for _, p := range []string{"docker", "br-", "veth", "virbr", "utun", "tailscale", "wg", "tun", "tap", "wsl", "vboxnet", "vmnet", "vethernet", "cni", "flannel"} {
			if strings.HasPrefix(lower, p) || strings.Contains(lower, "virtual") {
				virtual = true
				break
			}
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || !ip4.IsPrivate() {
				continue
			}
			score := 0
			if !virtual {
				score += 100
			}
			if routeIP != nil && ip4.Equal(routeIP) {
				score += 20
			}
			if score > bestScore {
				bestScore = score
				best = ip4
			}
		}
	}
	return best
}

// DiscoverSSDP sends M-SEARCH requests and collects unique gateway locations.
// It prefers binding to the primary non-virtual private IPv4 interface so
// multi-homed/VPN machines send multicast on the real LAN.
func DiscoverSSDP(ctx context.Context, timeout time.Duration) ([]string, error) {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	bindIP := preferredLANIPv4()
	if bindIP == nil {
		bindIP = net.IPv4zero
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: bindIP, Port: 0})
	if err != nil {
		conn, err = net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
		if err != nil {
			return nil, err
		}
	}
	defer conn.Close()
	dst := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
	for _, st := range ssdpSearchTargets {
		msg := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: " + st + "\r\n\r\n"
		_, _ = conn.WriteToUDP([]byte(msg), dst)
	}

	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	seen := map[string]bool{}
	var locations []string
	buf := make([]byte, 4096)
	for {
		if err := ctx.Err(); err != nil {
			break
		}
		_ = conn.SetReadDeadline(deadline)
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		resp, ok := ParseSSDPResponse(string(buf[:n]))
		if !ok || !isGatewayResponse(resp) || seen[resp.Location] {
			continue
		}
		vctx, cancel := context.WithTimeout(ctx, time.Second)
		_, valid := validateLocationURL(vctx, resp.Location)
		cancel()
		if valid != nil {
			continue
		}
		seen[resp.Location] = true
		locations = append(locations, resp.Location)
		if len(locations) >= 8 {
			break
		}
	}
	return locations, nil
}

// FindGateways discovers UPnP gateways and opens their descriptions. It
// never fails hard: unreachable routers are simply skipped.
func FindGateways(ctx context.Context, timeout time.Duration) []Gateway {
	locations, _ := DiscoverSSDP(ctx, timeout)
	var out []Gateway
	for _, loc := range locations {
		gw, err := OpenGateway(ctx, loc, nil)
		if err != nil {
			continue
		}
		out = append(out, gw)
	}
	return out
}
