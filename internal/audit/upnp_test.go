package audit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testServiceType = "urn:schemas-upnp-org:service:WANIPConnection:1"

const testDescription = `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0">
  <device>
    <deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType>
    <friendlyName>Home Router</friendlyName>
    <modelName>XR-500</modelName>
    <serviceList>
      <service>
        <serviceType>urn:schemas-upnp-org:service:WANPPPConnection:1</serviceType>
        <controlURL>/ctl/PPP</controlURL>
      </service>
    </serviceList>
    <deviceList>
      <device>
        <deviceType>urn:schemas-upnp-org:device:WANDevice:1</deviceType>
        <deviceList>
          <device>
            <deviceType>urn:schemas-upnp-org:device:WANConnectionDevice:1</deviceType>
            <serviceList>
              <service>
                <serviceType>` + testServiceType + `</serviceType>
                <controlURL>/ctl/IPConn</controlURL>
              </service>
            </serviceList>
          </device>
        </deviceList>
      </device>
    </deviceList>
  </device>
</root>`

var indexRe = regexp.MustCompile(`<NewPortMappingIndex>(\d+)</NewPortMappingIndex>`)

func newFakeRouter(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var deleted []string
	added := []string{}
	_ = added
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/desc.xml":
			fmt.Fprint(w, testDescription)
		case "/ctl/IPConn":
			body, _ := io.ReadAll(r.Body)
			text := string(body)
			switch {
			case strings.Contains(text, "GetExternalIPAddress"):
				fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetExternalIPAddressResponse xmlns:u="`+testServiceType+`"><NewExternalIPAddress>203.0.113.10</NewExternalIPAddress></u:GetExternalIPAddressResponse></s:Body></s:Envelope>`)
			case strings.Contains(text, "GetGenericPortMappingEntry"):
				m := indexRe.FindStringSubmatch(text)
				if len(m) < 2 {
					http.Error(w, "bad request", http.StatusBadRequest)
					return
				}
				switch m[1] {
				case "0":
					fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetGenericPortMappingEntryResponse xmlns:u="`+testServiceType+`"><NewExternalPort>554</NewExternalPort><NewProtocol>TCP</NewProtocol><NewInternalPort>554</NewInternalPort><NewInternalClient>192.168.1.31</NewInternalClient><NewEnabled>1</NewEnabled><NewDescription>camera</NewDescription><NewLeaseDuration>0</NewLeaseDuration></u:GetGenericPortMappingEntryResponse></s:Body></s:Envelope>`)
				case "1":
					fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetGenericPortMappingEntryResponse xmlns:u="`+testServiceType+`"><NewExternalPort>11434</NewExternalPort><NewProtocol>TCP</NewProtocol><NewInternalPort>11434</NewInternalPort><NewInternalClient>192.168.1.24</NewInternalClient><NewEnabled>1</NewEnabled><NewDescription>ollama</NewDescription><NewLeaseDuration>0</NewLeaseDuration></u:GetGenericPortMappingEntryResponse></s:Body></s:Envelope>`)
				default:
					w.WriteHeader(http.StatusInternalServerError)
					fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><faultcode>s:Client</faultcode><faultstring>UPnPError</faultstring><detail><UPnPError xmlns="urn:schemas-upnp-org:control-1-0"><errorCode>713</errorCode><errorDescription>SpecifiedArrayIndexValid</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`)
				}
			case strings.Contains(text, "DeletePortMapping"):
				deleted = append(deleted, text)
				fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:DeletePortMappingResponse xmlns:u="`+testServiceType+`"></u:DeletePortMappingResponse></s:Body></s:Envelope>`)
			case strings.Contains(text, "AddPortMapping"):
				added = append(added, text)
				fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:AddPortMappingResponse xmlns:u="`+testServiceType+`"></u:AddPortMappingResponse></s:Body></s:Envelope>`)
			default:
				http.Error(w, "unknown action", http.StatusBadRequest)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	return ts, &deleted
}

func TestOpenGatewayAndMappings(t *testing.T) {
	ts, deleted := newFakeRouter(t)
	ctx := context.Background()
	gw, err := OpenGateway(ctx, ts.URL+"/desc.xml", ts.Client())
	if err != nil {
		t.Fatalf("open gateway: %v", err)
	}
	if gw.Name() != "Home Router" || gw.ModelName != "XR-500" {
		t.Errorf("unexpected names: %q %q", gw.Name(), gw.ModelName)
	}
	// WANIPConnection is preferred over WANPPPConnection even when nested.
	if gw.ServiceType != testServiceType || gw.ControlURL != ts.URL+"/ctl/IPConn" {
		t.Errorf("unexpected service/control URL: %q %q", gw.ServiceType, gw.ControlURL)
	}

	ip, err := gw.ExternalIP(ctx)
	if err != nil || ip != "203.0.113.10" {
		t.Fatalf("external ip = %q, err = %v", ip, err)
	}

	mappings, err := gw.Mappings(ctx)
	if err != nil {
		t.Fatalf("mappings: %v", err)
	}
	if len(mappings) != 2 {
		t.Fatalf("want 2 mappings, got %d: %+v", len(mappings), mappings)
	}
	if mappings[0].ExternalPort != 554 || mappings[0].InternalClient != "192.168.1.31" || mappings[0].Protocol != "tcp" || !mappings[0].Enabled || mappings[0].Description != "camera" {
		t.Errorf("unexpected first mapping: %+v", mappings[0])
	}
	if mappings[1].ExternalPort != 11434 || mappings[1].InternalPort != 11434 || mappings[1].InternalClient != "192.168.1.24" {
		t.Errorf("unexpected second mapping: %+v", mappings[1])
	}

	if err := gw.DeleteMapping(ctx, "TCP", 554, ""); err != nil {
		t.Fatalf("delete mapping: %v", err)
	}
	if len(*deleted) != 1 {
		t.Fatalf("want 1 delete call, got %d", len(*deleted))
	}
	body := (*deleted)[0]
	if !strings.Contains(body, "<NewExternalPort>554</NewExternalPort>") || !strings.Contains(body, "<NewProtocol>TCP</NewProtocol>") {
		t.Errorf("unexpected delete body: %s", body)
	}
}

func TestGatewayDescriptionErrors(t *testing.T) {
	if _, err := ParseDeviceDescription("http://192.168.1.1/desc.xml", []byte("<root><device></device></root>")); err == nil {
		t.Error("missing WAN service must fail")
	}
	if _, err := ParseDeviceDescription("http://192.168.1.1/desc.xml", []byte("not xml")); err == nil {
		t.Error("invalid XML must fail")
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusServiceUnavailable)
	}))
	defer ts.Close()
	if _, err := OpenGateway(context.Background(), ts.URL, ts.Client()); err == nil {
		t.Error("non-200 description must fail")
	}
}

func TestMappingsFirstEntryError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/desc.xml" {
			fmt.Fprint(w, testDescription)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `<s:Envelope><s:Body><s:Fault><detail><UPnPError><errorCode>501</errorCode><errorDescription>Action Failed</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`)
	}))
	defer ts.Close()
	gw, err := OpenGateway(context.Background(), ts.URL+"/desc.xml", ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	_, err = gw.Mappings(context.Background())
	var upnpErr *UPnPError
	if !errors.As(err, &upnpErr) || upnpErr.Code != 501 {
		t.Fatalf("want UPnPError 501, got %v", err)
	}
	if err := gw.DeleteMapping(context.Background(), "TCP", 80, ""); err == nil {
		t.Error("expected delete error")
	}
}

func TestSOAPClientTimeoutIsBounded(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		fmt.Fprint(w, testDescription)
	}))
	defer slow.Close()
	client := &http.Client{Timeout: 50 * time.Millisecond}
	if _, err := OpenGateway(context.Background(), slow.URL+"/desc.xml", client); err == nil {
		t.Error("slow router must time out")
	}
}

func TestParseSSDPResponse(t *testing.T) {
	raw := "HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=120\r\nLocation: http://192.168.1.1:1900/desc.xml\r\nST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\nUSN: uuid:abc::urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\n\r\n"
	resp, ok := ParseSSDPResponse(raw)
	if !ok {
		t.Fatal("valid SSDP response not parsed")
	}
	if resp.Location != "http://192.168.1.1:1900/desc.xml" || !isGatewayResponse(resp) {
		t.Errorf("unexpected parse: %+v", resp)
	}
	if _, ok := ParseSSDPResponse("HTTP/1.1 404 Not Found\r\nLOCATION: x\r\n"); ok {
		t.Error("non-200 reply must be rejected")
	}
	if _, ok := ParseSSDPResponse("HTTP/1.1 200 OK\r\nST: upnp:rootdevice\r\n"); ok {
		t.Error("reply without LOCATION must be rejected")
	}
	other, _ := ParseSSDPResponse("HTTP/1.1 200 OK\r\nLOCATION: http://x/desc.xml\r\nST: urn:schemas-upnp-org:device:MediaRenderer:1\r\n")
	if isGatewayResponse(other) {
		t.Error("media renderer must not count as a gateway")
	}
}

func TestParseDeviceDescriptionRelativeControlURL(t *testing.T) {
	desc := `<?xml version="1.0"?><root><device><friendlyName>Router</friendlyName><serviceList><service><serviceType>urn:schemas-upnp-org:service:WANPPPConnection:1</serviceType><controlURL>ctl/PPP</controlURL></service></serviceList></device></root>`
	gw, err := ParseDeviceDescription("http://192.168.1.1:5000/upnp/desc.xml", []byte(desc))
	if err != nil {
		t.Fatal(err)
	}
	if gw.ControlURL != "http://192.168.1.1:5000/upnp/ctl/PPP" {
		t.Errorf("unexpected resolved control URL: %q", gw.ControlURL)
	}
	if gw.Name() != "Router" {
		t.Errorf("unexpected name: %q", gw.Name())
	}
}

func TestOpenGatewayValidatesLocation(t *testing.T) {
	ctx := context.Background()
	for _, loc := range []string{
		"https://192.168.1.1/desc.xml",
		"http://8.8.8.8/desc.xml",
		"http://[fe80::1]/desc.xml",
		"http://user:pass@192.168.1.1/desc.xml",
		"http://127.0.0.1/desc.xml",
		"http://2130706433/desc.xml",
		"http://0x7f000001/desc.xml",
		"http://169.254.169.254/latest/meta-data",
		"http://169.254.1.1/desc.xml",
		"file:///etc/passwd",
		"not a url",
	} {
		if _, err := OpenGateway(ctx, loc, nil); err == nil {
			t.Errorf("OpenGateway(%q) must be rejected", loc)
		}
	}
	for _, loc := range []string{
		"http://192.168.1.1/desc.xml",
		"http://10.0.0.1:5000/desc.xml",
		"http://172.16.0.1/desc.xml",
	} {
		if _, err := validateLocationURL(ctx, loc); err != nil {
			t.Errorf("validateLocationURL(%q) = %v, want allowed", loc, err)
		}
	}
}

func TestOpenGatewayRefusesRedirects(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, testDescription)
	}))
	defer target.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/desc.xml", http.StatusFound)
	}))
	defer redirector.Close()
	_, err := OpenGateway(context.Background(), redirector.URL+"/desc.xml", redirector.Client())
	if err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatalf("redirect must be refused with 302 error, got %v", err)
	}
	if hits.Load() != 0 {
		t.Errorf("redirect target was contacted %d times", hits.Load())
	}
}

func TestGatewayRemoteHostRoundTrip(t *testing.T) {
	var deleted, added string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/desc.xml":
			fmt.Fprint(w, testDescription)
		case "/ctl/IPConn":
			body, _ := io.ReadAll(r.Body)
			text := string(body)
			switch {
			case strings.Contains(text, "GetGenericPortMappingEntry"):
				m := indexRe.FindStringSubmatch(text)
				if len(m) < 2 || m[1] != "0" {
					w.WriteHeader(http.StatusInternalServerError)
					fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><detail><UPnPError><errorCode>713</errorCode><errorDescription>SpecifiedArrayIndexValid</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`)
					return
				}
				fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetGenericPortMappingEntryResponse xmlns:u="`+testServiceType+`"><NewRemoteHost>203.0.113.5</NewRemoteHost><NewExternalPort>554</NewExternalPort><NewProtocol>TCP</NewProtocol><NewInternalPort>554</NewInternalPort><NewInternalClient>192.168.1.31</NewInternalClient><NewEnabled>1</NewEnabled><NewDescription>camera</NewDescription><NewLeaseDuration>0</NewLeaseDuration></u:GetGenericPortMappingEntryResponse></s:Body></s:Envelope>`)
			case strings.Contains(text, "AddPortMapping"):
				added = text
				fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:AddPortMappingResponse xmlns:u="`+testServiceType+`"></u:AddPortMappingResponse></s:Body></s:Envelope>`)
			case strings.Contains(text, "DeletePortMapping"):
				deleted = text
				fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:DeletePortMappingResponse xmlns:u="`+testServiceType+`"></u:DeletePortMappingResponse></s:Body></s:Envelope>`)
			default:
				http.Error(w, "unknown action", http.StatusBadRequest)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	ctx := context.Background()
	gw, err := OpenGateway(ctx, ts.URL+"/desc.xml", ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	mappings, err := gw.Mappings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(mappings) != 1 || mappings[0].RemoteHost != "203.0.113.5" {
		t.Fatalf("RemoteHost not parsed: %+v", mappings)
	}
	if err := gw.DeleteMapping(ctx, "tcp", 554, "203.0.113.5"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(deleted, "<NewRemoteHost>203.0.113.5</NewRemoteHost>") {
		t.Errorf("DeleteMapping missing RemoteHost: %s", deleted)
	}
	if err := gw.AddMapping(ctx, PortMapping{
		ExternalPort: 554, Protocol: "tcp", InternalPort: 554,
		InternalClient: "192.168.1.31", RemoteHost: "203.0.113.5", Description: "camera", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(added, "<NewRemoteHost>203.0.113.5</NewRemoteHost>") {
		t.Errorf("AddMapping missing RemoteHost: %s", added)
	}
}

func TestGatewayAddMappingSOAP(t *testing.T) {
	var added string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/desc.xml":
			fmt.Fprint(w, testDescription)
		case "/ctl/IPConn":
			body, _ := io.ReadAll(r.Body)
			added = string(body)
			fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:AddPortMappingResponse xmlns:u="`+testServiceType+`"></u:AddPortMappingResponse></s:Body></s:Envelope>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	gw, err := OpenGateway(context.Background(), ts.URL+"/desc.xml", ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	err = gw.AddMapping(context.Background(), PortMapping{
		ExternalPort: 554, Protocol: "tcp", InternalPort: 554,
		InternalClient: "192.168.1.31", RemoteHost: "203.0.113.7", Description: "front & back camera", Enabled: true,
	})
	if err != nil {
		t.Fatalf("add mapping: %v", err)
	}
	for _, want := range []string{
		"<NewRemoteHost>203.0.113.7</NewRemoteHost>",
		"<NewExternalPort>554</NewExternalPort>", "<NewProtocol>TCP</NewProtocol>",
		"<NewInternalPort>554</NewInternalPort>", "<NewInternalClient>192.168.1.31</NewInternalClient>",
		"<NewEnabled>1</NewEnabled>", "<NewPortMappingDescription>front &amp; back camera</NewPortMappingDescription>",
		"<NewLeaseDuration>0</NewLeaseDuration>", "AddPortMapping",
	} {
		if !strings.Contains(added, want) {
			t.Errorf("AddMapping body missing %q: %s", want, added)
		}
	}
}

func TestOpenGatewayRejectsExternalControlURL(t *testing.T) {
	evilDesc := strings.Replace(testDescription, "/ctl/IPConn", "http://203.0.113.9/exfil", 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, evilDesc)
	}))
	defer ts.Close()
	if _, err := OpenGateway(context.Background(), ts.URL+"/desc.xml", ts.Client()); err == nil {
		t.Fatal("OpenGateway must reject an external ControlURL")
	}
	if _, err := validateLocationURL(context.Background(), "http://169.254.169.254/latest/meta-data"); err == nil {
		t.Fatal("validateLocationURL must reject cloud metadata IP 169.254.169.254")
	}
}

func TestXMLFieldHandlesAttributesAndBooleans(t *testing.T) {
	soap := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<u:GetGenericPortMappingEntryResponse xmlns:u="urn:test">` +
		`<NewExternalPort xmlns="" xsi:type="xsd:int">8080</NewExternalPort>` +
		`<NewEnabled xsi:type="xsd:boolean">false</NewEnabled>` +
		`</u:GetGenericPortMappingEntryResponse></s:Body></s:Envelope>`
	if got := xmlField(soap, "NewExternalPort"); got != "8080" {
		t.Errorf("xmlField with attributes = %q, want 8080", got)
	}
	if parseUPnPBool(xmlField(soap, "NewEnabled")) {
		t.Error("NewEnabled=false must parse as disabled")
	}
}

func TestGatewayMappingsReturnsErrorOnUnexpectedSOAPFailure(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/desc.xml":
			fmt.Fprint(w, testDescription)
		case "/ctl/IPConn":
			body, _ := io.ReadAll(r.Body)
			text := string(body)
			m := indexRe.FindStringSubmatch(text)
			if len(m) >= 2 && m[1] == "0" {
				fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetGenericPortMappingEntryResponse xmlns:u="`+testServiceType+`"><NewRemoteHost></NewRemoteHost><NewExternalPort>554</NewExternalPort><NewProtocol>TCP</NewProtocol><NewInternalPort>554</NewInternalPort><NewInternalClient>192.168.1.31</NewInternalClient><NewEnabled>1</NewEnabled><NewDescription>camera</NewDescription><NewLeaseDuration>0</NewLeaseDuration></u:GetGenericPortMappingEntryResponse></s:Body></s:Envelope>`)
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><detail><UPnPError><errorCode>501</errorCode><errorDescription>ActionFailed</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	gw, err := OpenGateway(context.Background(), ts.URL+"/desc.xml", ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gw.Mappings(context.Background()); err == nil {
		t.Fatal("expected error on unexpected mid-list SOAP 501 failure")
	}
}

func TestUPnPDeleteMappingProtocolAndEscape(t *testing.T) {
	var gotBody string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/desc.xml" {
			fmt.Fprint(w, testDescription)
			return
		}
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:DeletePortMappingResponse/></s:Body></s:Envelope>`)
	}))
	defer ts.Close()
	ctx := context.Background()
	gw, err := OpenGateway(ctx, ts.URL+"/desc.xml", ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if err := gw.DeleteMapping(ctx, `tcp</NewProtocol><evil>`, 8080, ""); err == nil {
		t.Fatal("malformed protocol must be rejected before sending")
	}
	if err := gw.DeleteMapping(ctx, "tcp", 8080, `x&<y`); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotBody, "<NewProtocol>TCP</NewProtocol>") || !strings.Contains(gotBody, "x&amp;&lt;y") {
		t.Fatalf("unexpected SOAP args: %s", gotBody)
	}
	if err := gw.AddMapping(ctx, PortMapping{Protocol: "GRE", ExternalPort: 8080, InternalPort: 80}); err == nil {
		t.Fatal("unsupported protocol must be rejected by AddMapping")
	}
}

func TestUPnPProdRejectsLoopbackAndLinkLocal(t *testing.T) {
	ctx := context.Background()
	for _, u := range []string{
		"http://127.0.0.1:8080/desc.xml",
		"http://[::1]:8080/desc.xml",
		"http://169.254.170.2/desc.xml",
		"http://169.254.1.5/desc.xml",
	} {
		if _, err := OpenGateway(ctx, u, nil); err == nil {
			t.Errorf("production OpenGateway must reject %s", u)
		}
	}
}

func TestUPnPOneBasedIndexAndHTTP200Fault(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/desc.xml" {
			// Unescaped ampersand in friendlyName must not break parsing.
			fmt.Fprint(w, strings.Replace(testDescription, "<friendlyName>Test Router</friendlyName>", "<friendlyName>Test & Router</friendlyName>", 1))
			return
		}
		b, _ := io.ReadAll(r.Body)
		text := string(b)
		m := indexRe.FindStringSubmatch(text)
		if len(m) < 2 {
			http.Error(w, "bad", 400)
			return
		}
		w.Header().Set("Content-Type", "text/xml")
		switch m[1] {
		case "0":
			w.WriteHeader(200)
			fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><detail><UPnPError><errorCode>713</errorCode><errorDescription>SpecifiedArrayIndexValid</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`)
		case "1", "3":
			port := "554"
			if m[1] == "3" {
				port = "8080"
			}
			fmt.Fprint(w, `<s:Envelope><s:Body><u:GetGenericPortMappingEntryResponse><NewExternalPort>`+port+`</NewExternalPort><NewProtocol>TCP</NewProtocol><NewInternalPort>`+port+`</NewInternalPort><NewInternalClient>192.168.1.20</NewInternalClient><NewEnabled>1</NewEnabled></u:GetGenericPortMappingEntryResponse></s:Body></s:Envelope>`)
		case "2":
			// One malformed row between valid ones must not abort the walk.
			fmt.Fprint(w, `<s:Envelope><s:Body><broken/></s:Body></s:Envelope>`)
		default:
			w.WriteHeader(500)
			fmt.Fprint(w, `<s:Envelope><s:Body><s:Fault><detail><UPnPError><errorCode>713</errorCode></UPnPError></detail></s:Fault></s:Body></s:Envelope>`)
		}
	}))
	defer ts.Close()
	gw, err := OpenGateway(context.Background(), ts.URL+"/desc.xml", ts.Client())
	if err != nil {
		t.Fatalf("unescaped ampersand description must parse: %v", err)
	}
	ms, err := gw.Mappings(context.Background())
	if err != nil {
		t.Fatalf("one-based list must succeed: %v", err)
	}
	if len(ms) != 2 || ms[0].ExternalPort != 554 || ms[1].ExternalPort != 8080 {
		t.Fatalf("unexpected mappings: %+v", ms)
	}
}

func TestSSDPReadDeadlineHonorsMXFloorBeforeQuietExit(t *testing.T) {
	start := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	overall := start.Add(1300 * time.Millisecond)
	mxFloor := start.Add(time.Second)
	// First reply at 50ms -> quietUntil 500ms must NOT cut off a router replying at 800ms.
	got := ssdpReadDeadline(overall, mxFloor, start.Add(500*time.Millisecond), 1)
	if !got.Equal(mxFloor) {
		t.Fatalf("quiet window must be floored at MX window (1s), got %v", got)
	}
	// Reply arriving near 900ms pushes quietUntil past mxFloor -> early exit allowed after MX window.
	got2 := ssdpReadDeadline(overall, mxFloor, start.Add(900*time.Millisecond).Add(450*time.Millisecond), 1)
	if !got2.Equal(overall) {
		t.Fatalf("expected min(quietUntil, overallDeadline)=%v, got %v", overall, got2)
	}
	// No locations yet -> full overall deadline (never early exit on zero replies).
	if got0 := ssdpReadDeadline(overall, mxFloor, time.Time{}, 0); !got0.Equal(overall) {
		t.Fatalf("zero locations must wait full SSDP timeout, got %v", got0)
	}
}
