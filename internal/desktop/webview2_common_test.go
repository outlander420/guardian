package desktop

import "testing"

func TestWebView2VersionCheck(t *testing.T) {
	if missingWebView2Error("", "0.0.0.0", "") == nil {
		t.Fatal("missing WebView2 pv values must produce an error instead of launching broken engine")
	}
	if missingWebView2Error("", "126.0.2592.113") != nil {
		t.Fatal("present WebView2 version must pass")
	}
	if webView2VersionPresent(" 0.0.0.0 ") {
		t.Fatal("0.0.0.0 placeholder must not count as installed")
	}
}
