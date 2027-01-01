package desktop

import (
	"errors"
	"strings"
)

// webView2URL is Microsoft's official Evergreen Runtime installer link.
const webView2ClientGUID = "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
const webView2URL = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

func webView2VersionPresent(values ...string) bool {
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" && v != "0.0.0.0" {
			return true
		}
	}
	return false
}

func missingWebView2Error(values ...string) error {
	if webView2VersionPresent(values...) {
		return nil
	}
	return errors.New("Guardian needs Microsoft's free WebView2 Runtime, which was not found on this PC. Download it from " + webView2URL + " (it is small and free from Microsoft), install it, then open Guardian again.")
}
