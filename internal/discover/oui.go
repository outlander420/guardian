package discover

import "strings"

// commonOUIs maps normalized 3-octet MAC prefixes (xx:yy:zz) for common
// consumer, router, camera, NAS and SBC hardware vendors.
var commonOUIs = map[string]string{
	// Raspberry Pi
	"b8:27:eb": "Raspberry Pi",
	"dc:a6:32": "Raspberry Pi",
	"e4:5f:01": "Raspberry Pi",
	"d8:3a:dd": "Raspberry Pi",
	"28:cd:c1": "Raspberry Pi",
	"2c:cf:67": "Raspberry Pi",
	// Apple
	"3c:22:fb": "Apple",
	"a4:83:e7": "Apple",
	"f0:18:98": "Apple",
	"ac:de:48": "Apple",
	"00:1c:b3": "Apple",
	"70:56:81": "Apple",
	"88:66:5a": "Apple",
	"c8:2a:14": "Apple",
	// Samsung
	"00:12:fb": "Samsung",
	"00:15:99": "Samsung",
	"28:39:5e": "Samsung",
	"50:01:bb": "Samsung",
	"8c:77:12": "Samsung",
	"a0:82:1f": "Samsung",
	// Google / Nest
	"f4:f5:d8": "Google",
	"54:60:09": "Google",
	"18:b4:30": "Nest",
	"64:16:66": "Nest",
	// Amazon / Ring
	"fc:65:de": "Amazon",
	"44:65:0d": "Amazon",
	"74:c2:46": "Amazon",
	"34:3e:a4": "Ring",
	"50:14:79": "Ring",
	// TP-Link
	"b0:4e:26": "TP-Link",
	"50:c7:bf": "TP-Link",
	"c0:25:e9": "TP-Link",
	"98:da:c4": "TP-Link",
	"60:32:b1": "TP-Link",
	// Netgear / Asus / Ubiquiti / MikroTik
	"a4:2b:8c": "Netgear",
	"28:c6:8e": "Netgear",
	"c0:3f:0e": "Netgear",
	"04:d4:c4": "Asus",
	"2c:56:dc": "Asus",
	"74:83:c2": "Ubiquiti",
	"fc:ec:da": "Ubiquiti",
	"d4:ca:6d": "MikroTik",
	// NAS & Cameras
	"00:11:32": "Synology",
	"24:5e:be": "QNAP",
	"00:08:9b": "QNAP",
	"c0:56:e3": "Hikvision",
	"44:19:b6": "Hikvision",
	"28:57:be": "Hikvision",
	"3c:ef:8c": "Dahua",
	"a0:bd:1d": "Dahua",
	"00:40:8c": "Axis",
	// Smart Home / Media / Consoles
	"00:17:88": "Philips Hue",
	"ec:b5:fa": "Philips Hue",
	"00:0e:58": "Sonos",
	"5c:aa:fd": "Sonos",
	"b8:3e:59": "Roku",
	"d8:31:34": "Roku",
	"24:0a:c4": "Espressif",
	"30:ae:a4": "Espressif",
	"7c:df:a1": "Espressif",
	"98:b6:e9": "Nintendo",
	"00:d9:d1": "PlayStation",
	"fc:0f:e6": "PlayStation",
	"28:18:78": "Xbox",
	// PC / NIC
	"00:1b:21": "Intel",
	"a4:4c:c8": "Dell",
	"3c:d9:2b": "HP",
	"28:d2:44": "Lenovo",
}

// LookupVendor returns a short hardware vendor name for a MAC address, or "".
func LookupVendor(mac string) string {
	norm := normalizeMAC(mac)
	if len(norm) < 8 {
		return ""
	}
	return commonOUIs[strings.ToLower(norm[:8])]
}
