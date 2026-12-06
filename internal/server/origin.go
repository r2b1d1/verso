package server

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ParseOrigin turns an address such as "https://notes.example.com/" into the
// origin a browser sends for it: lower case, without a default port or path.
func ParseOrigin(address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", fmt.Errorf("invalid address %q", address)
	}
	var problem error
	switch {
	case u.Scheme != "http" && u.Scheme != "https":
		problem = errors.New("must start with http:// or https://")
	case u.Hostname() == "" || strings.ContainsAny(u.Host, " *"):
		problem = errors.New("needs a host name")
	case u.User != nil:
		problem = errors.New("must not contain a user or password")
	case (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "":
		problem = errors.New("must not have a path, query or fragment: verso needs a host name of its own")
	}
	if problem != nil {
		return "", fmt.Errorf("address %q %w", address, problem)
	}
	host := strings.ToLower(u.Host)
	defaultPort := map[string]string{"http": ":80", "https": ":443"}[u.Scheme]
	host = strings.TrimSuffix(strings.TrimSuffix(host, defaultPort), ":")
	return u.Scheme + "://" + host, nil
}
