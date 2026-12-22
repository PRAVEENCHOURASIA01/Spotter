package tidy

import (
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// NewVersion returns the latest released version, or "" if there is nothing newer or no connection.
// GitHub answers releases/latest with a redirect to .../tag/v1.2.3, so nothing has to be downloaded.
func NewVersion(releases, current string) string {
	client := http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	reply, err := client.Head(releases)
	if err != nil {
		return ""
	}
	reply.Body.Close()
	latest := strings.TrimPrefix(path.Base(reply.Header.Get("Location")), "v")
	if !newer(latest, current) {
		return ""
	}
	return latest
}

func newer(a, b string) bool {
	left, okLeft := numbers(a)
	right, okRight := numbers(b)
	if !okLeft || !okRight {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return left[i] > right[i]
		}
	}
	return false
}

func numbers(version string) (parts [3]int, ok bool) {
	list := strings.Split(version, ".")
	if len(list) != len(parts) {
		return parts, false
	}
	for i, text := range list {
		n, err := strconv.Atoi(text)
		if err != nil || n < 0 {
			return parts, false
		}
		parts[i] = n
	}
	return parts, true
}
