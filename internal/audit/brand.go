package audit

import "strings"

type brandRule struct {
	brand   string
	needles []string
}

var routerBrandRules = []brandRule{
	{brand: "TP-Link", needles: []string{"tp-link", "tplink", "archer"}},
	{brand: "Netgear", needles: []string{"netgear", "nighthawk", "orbi"}},
	{brand: "Asus", needles: []string{"asus", "zenwifi"}},
	{brand: "Linksys", needles: []string{"linksys", "velop"}},
	{brand: "Xfinity", needles: []string{"xfinity", "xfi gateway", "comcast gateway"}},
}

// DetectBrand returns a confidently recognised router brand from UPnP
// friendly name or model text. Unknown or ambiguous text returns "".
func DetectBrand(text string) string {
	lower := strings.ToLower(strings.TrimSpace(text))
	if lower == "" {
		return ""
	}
	for _, rule := range routerBrandRules {
		for _, needle := range rule.needles {
			if strings.Contains(lower, needle) {
				return rule.brand
			}
		}
	}
	return ""
}

// Brand returns the router brand detected from the UPnP device description,
// or "" when it cannot be matched confidently.
func (g *UPnPGateway) Brand() string {
	if g == nil {
		return ""
	}
	return DetectBrand(g.FriendlyName + " " + g.ModelName)
}

// gatewayBrand uses a gateway's explicit Brand method when present, then
// falls back to matching its display name.
func gatewayBrand(gw Gateway) string {
	if gw == nil {
		return ""
	}
	if b, ok := gw.(interface{ Brand() string }); ok {
		if brand := strings.TrimSpace(b.Brand()); brand != "" {
			return brand
		}
	}
	return DetectBrand(gw.Name())
}

func firstGatewayBrand(gateways []Gateway) string {
	for _, gw := range gateways {
		if brand := gatewayBrand(gw); brand != "" {
			return brand
		}
	}
	return ""
}
