package childtest

import (
	"encoding/xml"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// serves is each device node hdiutil info names for each image attached whose hdid-pid, the
// image's diskimages-helper, is pid: the disks that process serves now, none where it serves none.
// A listing that cannot be read, or an hdid-pid that is not a number, is the error.
func serves(pid int) ([]string, error) {
	out, err := exec.Command("/usr/bin/hdiutil", "info", "-plist").Output() //nolint:noctx,forbidigo // run after the tests, whose contexts have ended; cli.process.1: the module has no runner
	if err != nil {
		return nil, fmt.Errorf("childtest: hdiutil info: %w", err)
	}
	return servesIn(out, pid)
}

// servesIn is serves of out, hdiutil info -plist's text.
func servesIn(out []byte, pid int) ([]string, error) {
	var doc plist
	if err := xml.Unmarshal(out, &doc); err != nil || len(doc.Items) != 1 {
		return nil, fmt.Errorf("childtest: hdiutil info -plist is not one plist: %w", err)
	}
	images, _ := doc.Items[0].get("images")
	var disks []string
	for _, image := range images.Items {
		v, ok := image.get("hdid-pid")
		if !ok {
			continue
		}
		got, err := strconv.Atoi(strings.TrimSpace(v.Text))
		if err != nil {
			return nil, fmt.Errorf("childtest: hdiutil info names an image with the hdid-pid %q: %w", v.Text, err)
		}
		if got != pid {
			continue
		}
		entities, _ := image.get("system-entities")
		for _, e := range entities.Items {
			if dev, ok := e.get("dev-entry"); ok && dev.Text != "" {
				disks = append(disks, dev.Text)
			}
		}
	}
	return disks, nil
}

// plist is a node of a property list as hdiutil writes one: an element, its text, and its children.
type plist struct {
	XMLName xml.Name
	Text    string  `xml:",chardata"`
	Items   []plist `xml:",any"`
}

// get is the value after the key named in the dict p, and whether it is there.
func (p plist) get(key string) (plist, bool) {
	for i := 0; i+1 < len(p.Items); i += 2 {
		if p.Items[i].XMLName.Local == "key" && p.Items[i].Text == key {
			return p.Items[i+1], true
		}
	}
	return plist{}, false
}
