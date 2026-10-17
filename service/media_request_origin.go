package service

import (
    "net/http"
    "net/url"
    "strings"
)

// BrowserMediaRequestAllowed supplements session ACLs with browser hotlink protection.
// Provider tickets use a different route and do not depend on browser headers.
func BrowserMediaRequestAllowed(r *http.Request) bool {
    site := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))
    if site != "" && site != "same-origin" && site != "none" { return false }
    value := r.Header.Get("Origin")
    if value == "" { return true }
    origin, err := url.Parse(value)
    if err != nil || origin.User != nil || origin.Host == "" || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" { return false }
    scheme := "http"
    if authRequestSecure(r) { scheme = "https" }
    expected := &url.URL{Scheme: scheme, Host: r.Host}
    return origin.Scheme == scheme && strings.EqualFold(origin.Hostname(), expected.Hostname()) && authOriginPort(origin) == authOriginPort(expected)
}
