package app

import (
	"net/http"
	"strings"
)

type recorder struct{ *strings.Builder }

func (recorder) Header() http.Header { return http.Header{} }
func (recorder) WriteHeader(int)     {}
