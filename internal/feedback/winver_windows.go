//go:build windows

package feedback

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// WindowsVersion names the Windows the app runs on, such as
// "Windows 11 Home 24H2 (26100.2605)". The registry still says "Windows 10"
// in ProductName on Windows 11, so the build number decides.
func WindowsVersion() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return "Windows"
	}
	defer k.Close()
	product, _, _ := k.GetStringValue("ProductName")
	display, _, _ := k.GetStringValue("DisplayVersion")
	build, _, _ := k.GetStringValue("CurrentBuild")
	ubr, _, errUBR := k.GetIntegerValue("UBR")
	var n int
	fmt.Sscan(build, &n)
	if n >= 22000 {
		product = strings.Replace(product, "Windows 10", "Windows 11", 1)
	}
	if product == "" {
		product = "Windows"
	}
	out := product
	if display != "" {
		out += " " + display
	}
	if build != "" {
		if errUBR == nil {
			build = fmt.Sprintf("%s.%d", build, ubr)
		}
		out += " (" + build + ")"
	}
	return out
}
