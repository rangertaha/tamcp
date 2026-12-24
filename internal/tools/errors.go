package tools

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
)

// RequestError describes a request that got no answer. The URL is left out, it
// can have an API key in it.
func RequestError(service string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return fmt.Errorf("can't reach %s: %w", service, err)
}

// StatusError describes an answer that isn't a success.
func StatusError(service, path string, status int, body []byte) error {
	msg := fmt.Sprintf("%s answered %d %s to %s", service, status, http.StatusText(status), path)
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		msg += fmt.Sprintf(", check the apikey of provider %q in the config", service)
	case http.StatusTooManyRequests:
		msg += ", wait before the next request"
	}
	if s := strings.TrimSpace(string(body)); s != "" {
		if r := []rune(s); len(r) > 240 {
			s = string(r[:240]) + "..."
		}
		msg += ": " + s
	}
	return errors.New(msg)
}

// FileError describes a file that can't be read.
func FileError(path string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return fmt.Errorf("can't read %s: %w", path, err)
}
