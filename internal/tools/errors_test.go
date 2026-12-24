package tools

import (
	"net/http"
	"strings"
	"testing"
)

// The URL of a failed request can have an API key in it.
func TestRequestErrorHidesURL(t *testing.T) {
	_, err := http.Get("http://127.0.0.1:1/bars?apikey=secret")
	if err == nil {
		t.Skip("something answers on port 1")
	}
	got := RequestError("massive", err).Error()
	if strings.Contains(got, "secret") || !strings.HasPrefix(got, "can't reach massive: ") {
		t.Errorf("got %q", got)
	}
}

func TestStatusError(t *testing.T) {
	got := StatusError("kalshi", "/markets", 401, []byte("no\n")).Error()
	want := `kalshi answered 401 Unauthorized to /markets, check the apikey of provider "kalshi" in the config: no`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
