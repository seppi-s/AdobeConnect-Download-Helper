package main

import (
	"fmt"
	"net/url"
	"strings"
)

// LinkInfo holds the parsed Adobe Connect room location and derived links.
type LinkInfo struct {
	Base         string
	RoomPath     string
	ViewLink     string
	DownloadLink string
}

// ParseAdobeLink accepts either a legacy "get-player" URL
// (https://host/system/get-player?urlPath=/roomid/) or a direct room URL
// (https://host/roomid?proto=true) and returns the direct view and
// content.zip download links.
func ParseAdobeLink(raw string) (LinkInfo, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return LinkInfo{}, fmt.Errorf("empty URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return LinkInfo{}, fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return LinkInfo{}, fmt.Errorf("URL must start with http:// or https://")
	}
	if u.Host == "" {
		return LinkInfo{}, fmt.Errorf("missing host in URL")
	}
	base := u.Scheme + "://" + u.Host

	var room string
	if qp := u.Query().Get("urlPath"); qp != "" {
		room = strings.Trim(qp, "/")
	} else {
		p := strings.Trim(u.Path, "/")
		p = strings.TrimSuffix(p, "/output/content.zip")
		p = strings.TrimSuffix(p, "/system/get-player")
		p = strings.Trim(p, "/")
		if i := strings.Index(p, "/output/"); i >= 0 {
			p = p[:i]
		}
		room = strings.Trim(p, "/")
	}
	if room == "" {
		return LinkInfo{}, fmt.Errorf("no urlPath parameter and no room id found in URL")
	}

	return LinkInfo{
		Base:         base,
		RoomPath:     room,
		ViewLink:     base + "/" + room + "?proto=true",
		DownloadLink: base + "/" + room + "/output/content.zip?download=zip",
	}, nil
}
