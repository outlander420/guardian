//go:build desktop && windows

package desktop

import "golang.org/x/sys/windows/registry"

// checkWebRuntime guards against webview_go's WebView2 constructor failure
// path on Windows machines without the Evergreen Runtime.
func checkWebRuntime() error {
	keys := []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
	}
	var versions []string
	for _, k := range keys {
		key, err := registry.OpenKey(k.root, k.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		pv, _, err := key.GetStringValue("pv")
		_ = key.Close()
		if err == nil {
			versions = append(versions, pv)
		}
	}
	return missingWebView2Error(versions...)
}
